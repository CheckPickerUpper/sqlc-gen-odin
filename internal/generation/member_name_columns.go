package generation

import (
	"fmt"
	"maps"
	"slices"

	"github.com/CheckPickerUpper/outcome"
	"github.com/sqlc-dev/plugin-sdk-go/plugin"
)

// columnStorage is how a column holds a project's own type: as the value of
// the type the column's SQL type maps to, or as the name of one of an enum's
// members.
//
//sumtype:decl
type columnStorage interface {
	isColumnStorage()
}

// storedAsRepresentation is a distinct type held as the value it is
// declared over, such as a Hex_Digest held as its string.
type storedAsRepresentation struct{}

// storedAsMemberName is an Odin enum held in a text column as the name of
// one of its members, as reflect.enum_string spells it.
type storedAsMemberName struct{}

func (storedAsRepresentation) isColumnStorage() {}
func (storedAsMemberName) isColumnStorage()     {}

// helperTemplates names the two templates that write the type's read and
// write helpers.
func (distinct distinctColumnType) helperTemplates() []string {
	switch distinct.storage.(type) {
	case storedAsMemberName:
		return []string{"member_name_read", "member_name_write"}
	case storedAsRepresentation:
	case nil:
	}
	return []string{"distinct_read", "distinct_write"}
}

// DistinctTypeStoragesError is one Odin type that a column_types entry
// declares as a distinct type and an enum_columns entry declares as an enum,
// which no column can be held as both.
type DistinctTypeStoragesError struct {
	Type         string
	FirstColumn  string
	SecondColumn string
}

// Error names the type and both entries.
func (disagree DistinctTypeStoragesError) Error() string {
	return fmt.Sprintf("entries %q and %q declare %s both as a distinct type and as an enum held by its members' names; declare it one way", disagree.FirstColumn, disagree.SecondColumn, disagree.Type)
}

// MemberNameColumnEngineError is an enum_columns entry for an engine whose
// SQL has an enum type of its own, which such a column is declared with.
type MemberNameColumnEngineError struct {
	Engine string
}

// Error names the engine and what to declare instead.
func (refused MemberNameColumnEngineError) Error() string {
	return fmt.Sprintf("enum_columns is for an engine without SQL enums, and %s has them; declare the column with one of its enums", refused.Engine)
}

// EnumColumnAlsoDeclaredError is a column that both column_types and
// enum_columns declare, which would give it two types.
type EnumColumnAlsoDeclaredError struct {
	Column string
}

// Error names the column and both options.
func (twice EnumColumnAlsoDeclaredError) Error() string {
	return fmt.Sprintf("column %q is declared by both column_types and enum_columns; declare it once", twice.Column)
}

// EnumColumnNotInSchemaError is an enum_columns entry naming no column of
// any table the schema declares.
type EnumColumnNotInSchemaError struct {
	Column string
}

// Error names the entry.
func (missing EnumColumnNotInSchemaError) Error() string {
	return fmt.Sprintf("enum_columns entry %q: the schema declares no table with this column", missing.Column)
}

// withEnumColumns is the block's column declarations with every
// enum_columns entry that a query parameter or result column refers to.
// An enum_columns entry declares a schema column rather than what a query
// reads, so one that no query refers to is left out rather than refused, and
// one that names no column of the schema is refused. The option is refused
// outright on an engine whose SQL has enums, before any entry is read, so an
// entry no query reads is refused there too.
func withEnumColumns(declarations map[string]columnTypeOption, enumColumns map[string]distinctTypeDeclaration, engine databaseEngine, catalog *plugin.Catalog, queries []*plugin.Query) outcome.Result[map[string]columnTypeOption] {
	if len(enumColumns) > 0 {
		switch engine.enumType.(type) {
		case sqlEnumType:
			return outcome.Err[map[string]columnTypeOption](MemberNameColumnEngineError{Engine: engine.name})
		case noSQLEnumType:
		case nil:
		}
	}
	schemaColumns := map[string]bool{}
	for _, schema := range catalog.GetSchemas() {
		for _, table := range schema.GetTables() {
			for _, column := range table.GetColumns() {
				schemaColumns[table.GetRel().GetName()+"."+column.GetName()] = true
			}
		}
	}
	referenced := referencedColumns(queries)
	merged := maps.Clone(declarations)
	for _, name := range slices.Sorted(maps.Keys(enumColumns)) {
		if _, declared := declarations[name]; declared {
			return outcome.Err[map[string]columnTypeOption](EnumColumnAlsoDeclaredError{Column: name})
		}
		if !schemaColumns[name] {
			return outcome.Err[map[string]columnTypeOption](EnumColumnNotInSchemaError{Column: name})
		}
		if _, isReferenced := referenced[name]; isReferenced {
			merged[name] = columnTypeOption{declaration: memberNameDeclaration{enum: enumColumns[name]}}
		}
	}
	return outcome.Ok(merged)
}
