package generation

import (
	"cmp"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/samber/mo"
	"github.com/sqlc-dev/plugin-sdk-go/plugin"

	"github.com/CheckPickerUpper/sqlc-gen-odin/internal/typemapping"
)

// odinField is one result column or one parameter of a query, as a field of
// the row or parameter struct the generated code declares.
type odinField struct {
	// Name is the Odin field name.
	Name string
	// SQLName is the column or parameter name as SQL spells it, which a failure reports.
	SQLName string
	// ValueType is the Odin type of a value that is present, such as string.
	ValueType string
	// Nullability says whether SQL NULL can arrive, making the field a Maybe(ValueType).
	Nullability nullability
	// Position is the zero-based column number of a result column, or the
	// one-based number of a parameter.
	Position int
	// Helper reads the column or writes the parameter.
	Helper string
	// Form is whether ValueType is the type the column's SQL type maps to,
	// or a project's distinct type over it.
	Form valueForm
}

// valueForm is how a field's Odin type relates to the Odin type its column's
// SQL type maps to.
//
//sumtype:decl
type valueForm interface {
	isValueForm()
}

// helperForm is a field whose Odin type is the one its helpers read and write.
type helperForm struct{}

// distinctForm is a field whose Odin type is a project's distinct type over
// representation, which its column's SQL type maps to.
type distinctForm struct {
	representation string
}

func (helperForm) isValueForm()   {}
func (distinctForm) isValueForm() {}

// nullability is whether a column or parameter can hold SQL NULL.
type nullability interface {
	isNullable() bool
}

// notNullable is a column or parameter that cannot hold SQL NULL.
type notNullable struct{}

// nullable is a column or parameter that can hold SQL NULL.
type nullable struct{}

func (notNullable) isNullable() bool { return false }
func (nullable) isNullable() bool    { return true }

// IsNullable reports whether the field is a Maybe, for the templates.
func (field odinField) IsNullable() bool {
	return field.Nullability.isNullable()
}

// OwnsMemory reports whether a read copies this field's value with the
// query's allocator. Other mapped types are held by value.
func (field odinField) OwnsMemory() bool {
	switch field.representation() {
	case "string", "[]u8":
		return true
	}
	return false
}

// representation is the Odin type the field's value is held as: the type a
// distinct type is declared over, and otherwise the field's own type.
func (field odinField) representation() string {
	switch form := field.Form.(type) {
	case distinctForm:
		return form.representation
	case helperForm:
	case nil:
	}
	return field.ValueType
}

// Owned is an expression holding the field's value as the type that frees
// it: a distinct type converted to the type it is declared over, and every
// other type as it is, because -vet-cast refuses a conversion to its own type.
func (field odinField) Owned(expression string) string {
	switch form := field.Form.(type) {
	case distinctForm:
		return form.representation + "(" + expression + ")"
	case helperForm:
	case nil:
	}
	return expression
}

// OdinType is the field's declared Odin type: Maybe(ValueType) when it is nullable.
func (field odinField) OdinType() string {
	if field.IsNullable() {
		return "Maybe(" + field.ValueType + ")"
	}
	return field.ValueType
}

// odinQuery is one sqlc query as the Odin declarations generated for it.
type odinQuery struct {
	// SQLName is the query's name in its `-- name:` comment, such as GetAuthor.
	SQLName string
	// Command is sqlc's command without its colon, such as one, which names the template that writes the procedure.
	Command         string
	ProcedureName   string
	ParamsName      string
	RowName         string
	RowsName        string // the struct a :many query's success holds its rows in
	ReadSoFarName   string // the struct an interrupted :many query holds its finished rows and the row it was reading in
	ResultName      string
	SQLConstantName string
	// SQLLiteral is the query text as an Odin string literal.
	SQLLiteral string
	Comments   []string
	Params     []odinField
	Columns    []odinField
}

// DestroyName is the name of the procedure that frees what the query's outcome
// owns. It is derived from the procedure's name rather than spelled a second
// time, so the two cannot disagree.
func (query odinQuery) DestroyName() string {
	return "destroy_" + query.ProcedureName + "_result"
}

// OutcomeName is the name of the procedure that turns the query's runner,
// once it is bound and stepped, into the query's outcome. It is a procedure
// of its own because the query's procedure releases the runner with defer,
// and Odin refuses a defer in a scope that ends with unreachable().
func (query odinQuery) OutcomeName() string {
	return query.ProcedureName + "_outcome"
}

// DestroyRowName is the name of the procedure that frees what one row of the
// query owns, which every outcome holding a row calls.
func (query odinQuery) DestroyRowName() string {
	return "destroy_" + query.ProcedureName + "_row"
}

// OwnsMemory reports whether any of the query's result columns is a value the
// outcome owns, which decides whether its row arm has anything to free.
func (query odinQuery) OwnsMemory() bool {
	return slices.ContainsFunc(query.Columns, odinField.OwnsMemory)
}

// odinQueryFile is the queries of one SQL file, generated into one Odin file.
type odinQueryFile struct {
	FileName string
	// Build is which builds compile the file, read from the SQL file's name.
	Build   fileBuild
	Queries []odinQuery
}

// QueryShapeError is a query sqlc accepted whose shape the plugin cannot generate Odin for.
type QueryShapeError struct {
	Query  string
	Reason string
}

// Error names the query and what about it cannot be generated.
func (shape QueryShapeError) Error() string {
	return fmt.Sprintf("query %q: %s", shape.Query, shape.Reason)
}

// queryModelBuilder holds what turning sqlc's queries into Odin declarations needs.
type queryModelBuilder struct {
	engine      databaseEngine
	types       typemapping.Table
	enums       sqlEnums
	keywords    odinKeywords
	columnTypes declaredColumnTypes
}

// readQueryModelBuilder reads the type table, enums and column declarations
// before any query is mapped to Odin.
func readQueryModelBuilder(request *plugin.GenerateRequest, engine databaseEngine, keywords odinKeywords, declarations map[string]columnTypeOption) mo.Result[queryModelBuilder] {
	return mo.Fold(typemapping.Load(),
		func(types typemapping.Table) mo.Result[queryModelBuilder] {
			return mo.Fold(readEngineEnums(request.GetCatalog(), engine, keywords),
				func(enums sqlEnums) mo.Result[queryModelBuilder] {
					return mo.Fold(readColumnTypes(declarations, request.GetQueries(), columnTypeResolver{engine: engine, types: types, keywords: keywords}),
						func(columnTypes declaredColumnTypes) mo.Result[queryModelBuilder] {
							return mo.Ok(queryModelBuilder{engine: engine, types: types, enums: enums, keywords: keywords, columnTypes: columnTypes})
						}, mo.Err[queryModelBuilder])
				}, mo.Err[queryModelBuilder])
		}, mo.Err[queryModelBuilder])
}

// buildQueryFiles groups the queries by their SQL file, in the order sqlc gives them.
func (builder queryModelBuilder) buildQueryFiles(queries []*plugin.Query) mo.Result[[]odinQueryFile] {
	outcome := mo.Ok([]odinQueryFile{})
	for _, query := range queries {
		outcome = mo.Fold(outcome,
			func(files []odinQueryFile) mo.Result[[]odinQueryFile] {
				return mo.Fold(builder.buildQuery(query),
					func(generated odinQuery) mo.Result[[]odinQueryFile] {
						sqlFileName := path.Base(query.GetFilename())
						fileName := sqlFileName + ".odin"
						position := slices.IndexFunc(files, func(file odinQueryFile) bool { return file.FileName == fileName })
						if position < 0 {
							files = append(files, odinQueryFile{FileName: fileName, Build: sqlFileBuild(sqlFileName), Queries: []odinQuery{}})
							position = len(files) - 1
						}
						files[position].Queries = append(files[position].Queries, generated)
						return mo.Ok(files)
					}, mo.Err[[]odinQueryFile])
			}, mo.Err[[]odinQueryFile])
	}
	return outcome
}

// buildQuery names a query's declarations and maps its parameters and columns.
func (builder queryModelBuilder) buildQuery(query *plugin.Query) mo.Result[odinQuery] {
	typeName := adaCase(query.GetName())
	generated := odinQuery{
		SQLName:         query.GetName(),
		Command:         strings.TrimPrefix(query.GetCmd(), ":"),
		ProcedureName:   snakeCase(query.GetName()),
		ParamsName:      typeName + "_Params",
		RowName:         typeName + "_Row",
		RowsName:        typeName + "_Rows",
		ReadSoFarName:   typeName + "_Read_So_Far",
		ResultName:      typeName + "_Result",
		SQLConstantName: screamingCase(query.GetName()) + "_SQL",
		SQLLiteral:      strconv.Quote(query.GetText()),
		Comments:        query.GetComments(),
		Params:          []odinField{},
		Columns:         []odinField{},
	}
	return mo.Fold(mo.TupleToResult(generated, builder.checkProcedureName(generated.ProcedureName)),
		func(checked odinQuery) mo.Result[odinQuery] {
			return mo.Fold(builder.buildParams(query),
				func(params []odinField) mo.Result[odinQuery] {
					return mo.Fold(builder.buildFields(query.GetName(), resultColumn{}, query.GetColumns(), columnPositions(len(query.GetColumns()))),
						func(columns []odinField) mo.Result[odinQuery] {
							checked.Params = params
							checked.Columns = columns
							return mo.Ok(checked)
						}, mo.Err[odinQuery])
				}, mo.Err[odinQuery])
		}, mo.Err[odinQuery])
}

// checkProcedureName refuses a query procedure name that is not an Odin
// identifier, is an Odin keyword, or is the destroy_result group's name, which
// the group declares inside `when ODIN_TEST` when a test-only query file
// exists, where the duplicate declaration check does not read it.
func (builder queryModelBuilder) checkProcedureName(name string) error {
	if name == destroyResultGroupName {
		return InvalidNameError{Source: "query", Name: name, Reason: "is the name of the generated group that frees every query's outcome; rename the query"}
	}
	return builder.keywords.checkIdentifier("query", name)
}

// columnPositions numbers result columns from zero.
func columnPositions(count int) []int {
	positions := make([]int, count)
	for position := range count {
		positions[position] = position
	}
	return positions
}

// buildParams maps the parameters in number order, refusing numbers that are not 1 to n.
func (builder queryModelBuilder) buildParams(query *plugin.Query) mo.Result[[]odinField] {
	params := slices.SortedFunc(slices.Values(query.GetParams()), func(left *plugin.Parameter, right *plugin.Parameter) int {
		return cmp.Compare(left.GetNumber(), right.GetNumber())
	})
	columns := make([]*plugin.Column, len(params))
	numbers := make([]int, len(params))
	for position, param := range params {
		if int(param.GetNumber()) != position+1 {
			return mo.Err[[]odinField](QueryShapeError{Query: query.GetName(), Reason: fmt.Sprintf("parameter numbers are not 1 to %d: found $%d at position %d", len(params), param.GetNumber(), position+1)})
		}
		columns[position] = param.GetColumn()
		numbers[position] = int(param.GetNumber())
	}
	return builder.buildFields(query.GetName(), queryParameter{}, columns, numbers)
}

// fieldRole is whether a field is a result column, which the generated code
// reads, or a parameter, which it writes.
type fieldRole interface {
	String() string
	sqlName(column *plugin.Column, position int) string
	helper(odinType sqlTypeInOdin) mo.Result[string]
}

// resultColumn is a field the generated code reads from a query result.
type resultColumn struct{}

// queryParameter is a field the generated code writes to a query parameter.
type queryParameter struct{}

func (resultColumn) String() string   { return "column" }
func (queryParameter) String() string { return "parameter" }

// sqlName is a result column's SQL name.
func (resultColumn) sqlName(column *plugin.Column, _ int) string {
	return column.GetName()
}

// sqlName is a parameter's SQL name, or a numbered name for an unnamed parameter.
func (queryParameter) sqlName(column *plugin.Column, position int) string {
	if column.GetName() == "" {
		return fmt.Sprintf("parameter_%d", position)
	}
	return column.GetName()
}

// sqlTypeInOdin is the Odin type of a SQL type and the helpers that read and
// write it. A declared [N]f32 vector has no read helper: it is written and
// matched, and nothing in the generated code reads one back.
type sqlTypeInOdin struct {
	valueType   string
	readHelper  mo.Option[string]
	writeHelper string
	form        valueForm
}

// UnreadVectorError is a declared [N]f32 vector a query selects as a result
// column, which the generated code has no helper to read.
type UnreadVectorError struct {
	OdinType string
}

// Error names the vector type and what the generated code does with one.
func (unread UnreadVectorError) Error() string {
	return fmt.Sprintf("a %s vector is only written and matched; the generated code does not read one back, so select another column", unread.OdinType)
}

// helper reads a result column.
func (resultColumn) helper(odinType sqlTypeInOdin) mo.Result[string] {
	return mo.Fold(odinType.readHelper, mo.Ok[string], func(error) mo.Result[string] {
		return mo.Err[string](UnreadVectorError{OdinType: odinType.valueType})
	})
}

// helper writes a query parameter.
func (queryParameter) helper(odinType sqlTypeInOdin) mo.Result[string] {
	return mo.Ok(odinType.writeHelper)
}

// buildFields maps columns to Odin fields: their names, their types and their helpers.
func (builder queryModelBuilder) buildFields(queryName string, role fieldRole, columns []*plugin.Column, positions []int) mo.Result[[]odinField] {
	return mo.Fold(builder.fieldNames(queryName, role, columns, positions),
		func(names []string) mo.Result[[]odinField] {
			outcome := mo.Ok([]odinField{})
			for position, column := range columns {
				outcome = mo.Fold(outcome,
					func(fields []odinField) mo.Result[[]odinField] {
						return mo.Fold(builder.buildField(queryName, role, column, positions[position]),
							func(field odinField) mo.Result[[]odinField] {
								field.Name = names[position]
								return mo.Ok(append(fields, field))
							}, mo.Err[[]odinField])
					}, mo.Err[[]odinField])
			}
			return outcome
		}, mo.Err[[]odinField])
}

// UnmappableColumnError is a column or parameter whose SQL type has no Odin type.
type UnmappableColumnError struct {
	Query   string
	Role    fieldRole
	Column  string
	SQLType string
	Cause   error
}

// Error names the query, the column and its SQL type.
func (unmappable UnmappableColumnError) Error() string {
	return fmt.Sprintf("query %q: %s %q: %v", unmappable.Query, unmappable.Role, unmappable.Column, unmappable.Cause)
}

// Unwrap returns the table's refusal.
func (unmappable UnmappableColumnError) Unwrap() error {
	return unmappable.Cause
}

// UnsupportedArrayError is an array or sqlc.slice with no Odin mapping.
type UnsupportedArrayError struct{}

func (UnsupportedArrayError) Error() string {
	return "arrays and sqlc.slice have no Odin mapping yet"
}

// UnsupportedEmbedError is a sqlc.embed with no Odin mapping.
type UnsupportedEmbedError struct{}

func (UnsupportedEmbedError) Error() string {
	return "sqlc.embed has no Odin mapping yet"
}

// buildField finds a column's Odin type from its declaration, the type table
// or the catalog's enums, keeping the nullability sqlc reports.
func (builder queryModelBuilder) buildField(queryName string, role fieldRole, column *plugin.Column, position int) mo.Result[odinField] {
	sqlType := builder.engine.typeKey(column.GetType())
	sqlName := role.sqlName(column, position)
	refuse := func(cause error) mo.Result[odinField] {
		return mo.Err[odinField](UnmappableColumnError{Query: queryName, Role: role, Column: sqlName, SQLType: sqlType, Cause: cause})
	}
	if column.GetIsArray() || column.GetIsSqlcSlice() {
		return refuse(UnsupportedArrayError{})
	}
	return mo.Fold(mo.EmptyableToOption(column.GetEmbedTable()),
		func(*plugin.Identifier) mo.Result[odinField] { return refuse(UnsupportedEmbedError{}) },
		func(error) mo.Result[odinField] {
			return mo.Fold(builder.odinTypeOf(column, sqlType),
				func(odinType sqlTypeInOdin) mo.Result[odinField] {
					fieldNullability := nullability(notNullable{})
					if !column.GetNotNull() {
						fieldNullability = nullable{}
					}
					return mo.Fold(role.helper(odinType),
						func(helper string) mo.Result[odinField] {
							return mo.Ok(odinField{
								Name: "", SQLName: sqlName, ValueType: odinType.valueType,
								Nullability: fieldNullability, Position: position, Helper: helper, Form: odinType.form,
							})
						}, refuse)
				}, refuse)
		})
}

// odinTypeOf uses a column's declaration when present, otherwise its SQL type
// in the type table or among the catalog's enums.
func (builder queryModelBuilder) odinTypeOf(column *plugin.Column, sqlType string) mo.Result[sqlTypeInOdin] {
	declared, found := builder.columnTypes.byColumn[qualifiedColumnName(column)]
	return mo.Fold(mo.TupleToOption(declared, found), mo.Ok[sqlTypeInOdin],
		func(error) mo.Result[sqlTypeInOdin] {
			return mo.Fold(builder.types.Lookup(builder.engine.name, sqlType),
				func(mapping typemapping.Mapping) mo.Result[sqlTypeInOdin] {
					return mo.Ok(sqlTypeInOdin{valueType: mapping.OdinType, readHelper: mo.Some(mapping.ReadHelper), writeHelper: mapping.WriteHelper, form: helperForm{}})
				},
				func(lookupError error) mo.Result[sqlTypeInOdin] {
					return mo.Fold(builder.enums.find(column.GetType()),
						func(enum odinEnum) mo.Result[sqlTypeInOdin] {
							return mo.Ok(sqlTypeInOdin{valueType: enum.TypeName, readHelper: mo.Some(enum.ReadHelper), writeHelper: enum.WriteHelper, form: helperForm{}})
						},
						func(error) mo.Result[sqlTypeInOdin] { return mo.Err[sqlTypeInOdin](lookupError) })
				})
		})
}

// DuplicateFieldError is two columns or parameters of one query that become the same Odin field.
type DuplicateFieldError struct {
	Query string
	Role  fieldRole
	Name  string
}

// Error names the query and the field name used twice.
func (duplicate DuplicateFieldError) Error() string {
	return fmt.Sprintf("query %q: two %ss become field %q; give one an alias in SQL", duplicate.Query, duplicate.Role, duplicate.Name)
}

// fieldNames names each field after its column. A name used by more than one
// column is qualified with each column's table alias or table, so a JOIN of
// authors.id and books.id gives authors_id and books_id.
func (builder queryModelBuilder) fieldNames(queryName string, role fieldRole, columns []*plugin.Column, positions []int) mo.Result[[]string] {
	names := make([]string, len(columns))
	uses := map[string]int{}
	for position, column := range columns {
		names[position] = snakeCase(role.sqlName(column, positions[position]))
		uses[names[position]]++
	}
	for position, column := range columns {
		if uses[names[position]] < 2 {
			continue
		}
		table := cmp.Or(column.GetTableAlias(), column.GetTable().GetName())
		if table == "" {
			return mo.Err[[]string](DuplicateFieldError{Query: queryName, Role: role, Name: names[position]})
		}
		names[position] = snakeCase(table) + "_" + names[position]
	}
	seen := map[string]bool{}
	outcome := mo.Ok(names)
	for position, name := range names {
		outcome = mo.Fold(outcome,
			func(checkedNames []string) mo.Result[[]string] {
				if seen[name] {
					return mo.Err[[]string](DuplicateFieldError{Query: queryName, Role: role, Name: name})
				}
				seen[name] = true
				return mo.TupleToResult(checkedNames, builder.keywords.checkIdentifier(fmt.Sprintf("query %q %s %q becomes field", queryName, role, role.sqlName(columns[position], positions[position])), name))
			}, mo.Err[[]string])
	}
	return outcome
}
