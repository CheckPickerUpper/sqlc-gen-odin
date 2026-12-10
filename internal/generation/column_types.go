package generation

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"

	"github.com/CheckPickerUpper/outcome"
	"github.com/samber/mo"
	"github.com/sqlc-dev/plugin-sdk-go/plugin"

	"github.com/CheckPickerUpper/sqlc-gen-odin/internal/typemapping"
)

// UnusedColumnTypeError is a column_types entry that no query field refers to.
type UnusedColumnTypeError struct {
	Column string
}

// Error names the entry that no query uses, even if its column is in the schema.
func (unused UnusedColumnTypeError) Error() string {
	return fmt.Sprintf("column_types entry %q: no query parameter or result column refers to this table and column", unused.Column)
}

// ColumnTypeDeclarationError is a column_types entry whose Odin type the
// engine cannot bind: no vector form for an [N]f32, or no single helper pair
// in the type table for any other type.
type ColumnTypeDeclarationError struct {
	Column string
	Cause  error
}

// Error names the declaration and why it cannot be bound.
func (invalid ColumnTypeDeclarationError) Error() string {
	return fmt.Sprintf("column_types entry %q: %v", invalid.Column, invalid.Cause)
}

// Unwrap returns why the declaration cannot be bound.
func (invalid ColumnTypeDeclarationError) Unwrap() error {
	return invalid.Cause
}

// declaredColumnTypes is the Odin type of each declared table.column, and the
// distinct types among them, whose helpers and imports the block writes.
type declaredColumnTypes struct {
	byColumn map[string]sqlTypeInOdin
	distinct distinctTypeSet
}

// columnTypeResolver holds what resolving a column_types entry needs.
type columnTypeResolver struct {
	engine   databaseEngine
	types    typemapping.Table
	keywords odinKeywords
}

// readColumnTypes resolves every declaration and refuses one that no query
// parameter or result column uses.
func readColumnTypes(declarations map[string]columnTypeOption, queries []*plugin.Query, resolver columnTypeResolver) mo.Result[declaredColumnTypes] {
	resolved := mo.Ok(declaredColumnTypes{byColumn: map[string]sqlTypeInOdin{}, distinct: distinctTypeSet{ordered: []distinctColumnType{}}})
	if len(declarations) == 0 {
		return resolved
	}
	referenced := referencedColumns(queries)
	for _, name := range slices.Sorted(maps.Keys(declarations)) {
		resolved = mo.Fold(resolved,
			func(columnTypes declaredColumnTypes) mo.Result[declaredColumnTypes] {
				column, isReferenced := referenced[name]
				if !isReferenced {
					return mo.Err[declaredColumnTypes](UnusedColumnTypeError{Column: name})
				}
				return outcome.Fold(resolver.resolve(name, declarations[name].declaration, column, columnTypes.distinct),
					func(declared declaredColumnTypes) mo.Result[declaredColumnTypes] {
						maps.Copy(declared.byColumn, columnTypes.byColumn)
						return mo.Ok(declared)
					},
					func(lookupError error) mo.Result[declaredColumnTypes] {
						return mo.Err[declaredColumnTypes](ColumnTypeDeclarationError{Column: name, Cause: lookupError})
					})
			}, mo.Err[declaredColumnTypes])
	}
	return resolved
}

// referencedColumns is every source column a query parameter or result
// column refers to, by its table and column name.
func referencedColumns(queries []*plugin.Query) map[string]*plugin.Column {
	referenced := map[string]*plugin.Column{}
	for _, query := range queries {
		columns := slices.Clone(query.GetColumns())
		for _, parameter := range query.GetParams() {
			columns = append(columns, parameter.GetColumn())
		}
		for _, column := range columns {
			if name := qualifiedColumnName(column); name != "" {
				referenced[name] = column
			}
		}
	}
	return referenced
}

// EmptyColumnTypeError is a column_types entry that declares no type.
type EmptyColumnTypeError struct{}

// Error says what the entry lacks.
func (EmptyColumnTypeError) Error() string {
	return "the entry declares no Odin type"
}

// resolve gives one declared column its Odin type: one of the plugin's own,
// or a distinct type added to the block's set of them.
func (resolver columnTypeResolver) resolve(name string, declared columnTypeDeclaration, column *plugin.Column, distinct distinctTypeSet) outcome.Result[declaredColumnTypes] {
	switch declaration := declared.(type) {
	case pluginColumnType:
		return outcome.Fold(outcome.TupleToResult(resolveDeclaredType(declaration.odinType, resolver.engine, resolver.types).Get()),
			func(odinType sqlTypeInOdin) outcome.Result[declaredColumnTypes] {
				return outcome.Ok(declaredColumnTypes{byColumn: map[string]sqlTypeInOdin{name: odinType}, distinct: distinct})
			}, outcome.Err[declaredColumnTypes])
	case distinctTypeDeclaration:
		return resolver.addDistinct(name, declaration, column, distinct, storedAsRepresentation{})
	case memberNameDeclaration:
		switch resolver.engine.enumType.(type) {
		case noSQLEnumType:
			return resolver.addDistinct(name, declaration.enum, column, distinct, storedAsMemberName{})
		case sqlEnumType:
		case nil:
		}
		return outcome.Err[declaredColumnTypes](MemberNameColumnEngineError{Engine: resolver.engine.name})
	case nil:
	}
	return outcome.Err[declaredColumnTypes](EmptyColumnTypeError{})
}

// addDistinct gives one declared column a project's own type, held as the
// storage says, and adds the type to the block's set of them.
func (resolver columnTypeResolver) addDistinct(name string, declaration distinctTypeDeclaration, column *plugin.Column, distinct distinctTypeSet, storage columnStorage) outcome.Result[declaredColumnTypes] {
	return outcome.Fold(resolveDistinctType(name, declaration, column, resolver.engine, resolver.types, resolver.keywords, storage),
		func(resolved distinctColumnType) outcome.Result[declaredColumnTypes] {
			return outcome.Fold(distinct.with(resolved),
				func(extended distinctTypeSet) outcome.Result[declaredColumnTypes] {
					return outcome.Ok(declaredColumnTypes{byColumn: map[string]sqlTypeInOdin{name: resolved.sqlType()}, distinct: extended})
				}, outcome.Err[declaredColumnTypes])
		}, outcome.Err[declaredColumnTypes])
}

// float32Vector is an Odin array of a fixed, positive count of f32, such as
// [384]f32: the declaration of a vector column of that many dimensions.
var float32Vector = regexp.MustCompile(`^\[[1-9][0-9]*\]f32$`)

// UnsupportedVectorError is a declared [N]f32 vector for an engine that has
// no vector form this plugin writes.
type UnsupportedVectorError struct {
	Engine   string
	OdinType string
}

// Error names the vector type and the engine that cannot bind it.
func (unsupported UnsupportedVectorError) Error() string {
	return fmt.Sprintf("Odin type %q is a float32 vector, and engine %s has no vector form the generated code binds", unsupported.OdinType, unsupported.Engine)
}

// resolveDeclaredType gives a declared Odin type its helpers: a fixed-length
// f32 array binds through the engine's vector writer, and every other type
// through its row in the type table.
func resolveDeclaredType(declared string, engine databaseEngine, types typemapping.Table) mo.Result[sqlTypeInOdin] {
	if float32Vector.MatchString(declared) {
		return mo.Fold(engine.float32VectorWriter,
			func(writer string) mo.Result[sqlTypeInOdin] {
				return mo.Ok(sqlTypeInOdin{valueType: declared, readHelper: mo.None[string](), writeHelper: writer, form: helperForm{}})
			},
			func(error) mo.Result[sqlTypeInOdin] {
				return mo.Err[sqlTypeInOdin](UnsupportedVectorError{Engine: engine.name, OdinType: declared})
			})
	}
	return mo.Fold(types.LookupOdin(engine.name, declared),
		func(mapping typemapping.Mapping) mo.Result[sqlTypeInOdin] {
			return mo.Ok(sqlTypeInOdin{valueType: mapping.OdinType, readHelper: mo.Some(mapping.ReadHelper), writeHelper: mapping.WriteHelper, form: helperForm{}})
		}, mo.Err[sqlTypeInOdin])
}

// qualifiedColumnName identifies a query field by its source table and column,
// not its result alias or the name supplied to sqlc.arg.
func qualifiedColumnName(column *plugin.Column) string {
	table := column.GetTable().GetName()
	name := cmp.Or(column.GetOriginalName(), column.GetName())
	if table == "" || name == "" {
		return ""
	}
	return table + "." + name
}
