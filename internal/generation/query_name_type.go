package generation

import (
	"fmt"
	"slices"

	"github.com/samber/mo"
)

// queryNameType is the Odin type a generated Query_Error holds the failed
// query's name as, which the query_name_type option chooses.
//
//sumtype:decl
type queryNameType interface {
	// odinType is the type as query_outcomes.odin names it.
	odinType() string
	// packageImports is the import the type needs, or none.
	packageImports() []odinImport
}

// plainQueryName is a query name held as a bare string, the default.
type plainQueryName struct{}

// distinctQueryName is a query name held as a distinct type the project
// declares, such as kinds.Query_Name. A query procedure builds its
// Query_Error with the name as an untyped string constant, which Odin gives
// the field's type, so only the field names the type.
type distinctQueryName struct {
	name distinctTypeName
}

func (plainQueryName) odinType() string             { return "string" }
func (plainQueryName) packageImports() []odinImport { return []odinImport{} }

func (distinct distinctQueryName) odinType() string { return distinct.name.QualifiedType() }
func (distinct distinctQueryName) packageImports() []odinImport {
	return []odinImport{distinct.name.packageImport}
}

// queryOutcomesModel is what the query_outcomes template reads.
type queryOutcomesModel struct {
	// QueryNameType is the type of Query_Error's query_name field.
	QueryNameType string
}

// readQueryOutcomesModel is the query_outcomes template's model for a
// block's query name type.
func readQueryOutcomesModel(queryName queryNameType) queryOutcomesModel {
	return queryOutcomesModel{QueryNameType: queryName.odinType()}
}

// QueryNameTypeError is a query_name_type option the generated code cannot
// name, with why.
type QueryNameTypeError struct {
	Cause error
}

// Error names the option and why its type cannot be named.
func (invalid QueryNameTypeError) Error() string {
	return fmt.Sprintf("plugin option \"query_name_type\": %v", invalid.Cause)
}

// Unwrap returns why the type cannot be named.
func (invalid QueryNameTypeError) Unwrap() error {
	return invalid.Cause
}

// QueryNameImportDisagreeError is a query_name_type whose qualifier a
// column_types entry imports from another path.
type QueryNameImportDisagreeError struct {
	Alias         string
	Column        string
	ColumnPath    string
	QueryNamePath string
}

// Error names the qualifier, the column_types entry and both paths.
func (disagree QueryNameImportDisagreeError) Error() string {
	return fmt.Sprintf("plugin option \"query_name_type\" imports %s from %q, and column_types entry %q imports it from %q; give one package one path", disagree.Alias, disagree.QueryNamePath, disagree.Column, disagree.ColumnPath)
}

// readQueryNameType reads the query_name_type option: a bare string when it
// is not set, and otherwise the distinct type it names, refusing a type the
// generated code cannot name, a qualifier another import already takes, and
// a qualifier a column_types entry imports from another path.
func readQueryNameType(setting mo.Option[distinctTypeDeclaration], keywords odinKeywords, takenAliases []string, distinct distinctTypeSet) mo.Result[queryNameType] {
	return mo.Fold(setting,
		func(declared distinctTypeDeclaration) mo.Result[queryNameType] {
			return mo.Fold(readDistinctTypeName(declared, keywords),
				func(name distinctTypeName) mo.Result[queryNameType] {
					if slices.Contains(takenAliases, name.packageImport.alias) {
						return mo.Err[queryNameType](QueryNameTypeError{Cause: DistinctTypeAliasError{Type: name.QualifiedType(), Alias: name.packageImport.alias, Refusal: AliasAlreadyImported{}}})
					}
					for _, column := range distinct.ordered {
						columnImport := column.name.packageImport
						if columnImport.alias == name.packageImport.alias && columnImport.path != name.packageImport.path {
							return mo.Err[queryNameType](QueryNameImportDisagreeError{Alias: columnImport.alias, Column: column.column, ColumnPath: columnImport.path, QueryNamePath: name.packageImport.path})
						}
					}
					return mo.Ok[queryNameType](distinctQueryName{name: name})
				},
				func(cause error) mo.Result[queryNameType] {
					return mo.Err[queryNameType](QueryNameTypeError{Cause: cause})
				})
		},
		func(error) mo.Result[queryNameType] { return mo.Ok[queryNameType](plainQueryName{}) })
}

// withPackageImports is the imports with each of added the list does not
// already hold, so a package two declarations name is imported once.
func withPackageImports(imports []odinImport, added []odinImport) []odinImport {
	joined := slices.Clone(imports)
	for _, candidate := range added {
		if !slices.Contains(joined, candidate) {
			joined = append(joined, candidate)
		}
	}
	return joined
}
