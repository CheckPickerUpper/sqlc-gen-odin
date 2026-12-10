package generation

import (
	"fmt"
	"strings"

	"github.com/samber/mo"
	"github.com/sqlc-dev/plugin-sdk-go/plugin"
	"github.com/sqlc-dev/plugin-sdk-go/sdk"
)

// databaseEngine is one sqlc engine the plugin generates Odin for: the
// binding package the generated code calls and how sqlc spells its types.
type databaseEngine struct {
	// name is sqlc's engine name, which also names the engine's template folder
	// and its rows in the type table.
	name string
	// bindingAlias is the name the generated code imports the binding package as.
	bindingAlias string
	// typeKey turns a column type as sqlc reports it into the SQL type the type table is keyed by.
	typeKey func(identifier *plugin.Identifier) string
	// float32VectorWriter is the runtime helper that binds a declared [N]f32
	// vector in the form the engine's vector extension reads, or none when
	// the engine has no such extension this plugin writes for.
	float32VectorWriter mo.Option[string]
	// failures is every failure the engine's generated outcomes can hold
	// whatever the block's interrupted_reads: Query_Error and each member of
	// its Query_Failure. interruptedReads adds the one a read that stops part
	// way is reported as. The error_codes option gives each one its code.
	failures []string
	// interruptedReads is whether a block of the engine chooses, with the
	// interrupted_reads option, what a query that stops part way through
	// reading its result returns.
	interruptedReads interruptedReadsSupport
	// runtimeImport is whether a block of the engine can name its runtime
	// through another generated package, with the runtime_import option.
	runtimeImport runtimeImportSupport
	// enumType is whether the engine's SQL has an enum type, which sqlc
	// reports in the catalog and the plugin writes as an Odin enum.
	enumType enumTypeSupport
	// fixedNonFailures is every outcome member the engine's templates and
	// runtime declare that is no failure, whatever the queries and the
	// block's interrupted_reads are: each success, such as Executed, and each
	// member of a union a failure holds, such as Column_Failed. Each query's
	// row and rows structs are successes too, named from the query.
	fixedNonFailures []string
}

// enumTypeSupport is whether an engine's SQL has an enum type.
//
//sumtype:decl
type enumTypeSupport interface {
	isEnumTypeSupport()
}

// sqlEnumType is an engine whose enums the plugin writes as Odin enums, read
// and written by the enum_read and enum_write templates of its folder.
type sqlEnumType struct{}

// noSQLEnumType is an engine whose SQL has no enum type, so sqlc never reports
// one for it: sqlc's SQLite engine builds no CREATE TYPE and no column with
// enum values. The plugin has no Odin for one, and refuses a catalog that
// carries one.
type noSQLEnumType struct{}

func (sqlEnumType) isEnumTypeSupport()   {}
func (noSQLEnumType) isEnumTypeSupport() {}

// UnsupportedEngineError is an engine in sqlc.yaml this plugin has no binding for.
type UnsupportedEngineError struct {
	Engine    string
	Supported []string
}

// Error names the engine and the engines the plugin supports.
func (unsupported UnsupportedEngineError) Error() string {
	return fmt.Sprintf("engine %q is not supported; sqlc-gen-odin supports %s", unsupported.Engine, strings.Join(unsupported.Supported, " and "))
}

// supportedEngines is every engine the plugin generates code for.
func supportedEngines() []databaseEngine {
	return []databaseEngine{
		{
			name: "postgresql", bindingAlias: "pq", typeKey: postgresqlTypeKey, float32VectorWriter: mo.None[string](),
			failures: []string{
				"Query_Error", "Server_Error", "Client_Error", "Unexpected_Result_Status", "Column_Count_Mismatch",
				"Row_Not_Found", "Column_Text_Unreadable", "Affected_Row_Count_Unreadable", "Allocation_Failure",
			},
			enumType:         sqlEnumType{},
			runtimeImport:    ownRuntimeOnly{},
			interruptedReads: interruptedReadsFixed{},
			fixedNonFailures: []string{"Executed", "Rows_Affected", "Nothing_Failed"},
		},
		{
			name: "sqlite", bindingAlias: "sqlite3", typeKey: sqliteTypeKey, float32VectorWriter: mo.Some("write_f32_vector"),
			failures: []string{
				"Query_Error", "Sqlite_Error", "Column_Count_Mismatch", "Row_Not_Found", "Column_Storage_Mismatch",
				"Column_Text_Unreadable", "Column_Integer_Unreadable", "Allocation_Failure", "Column_Read_Failed",
			},
			enumType:         noSQLEnumType{},
			runtimeImport:    runtimeImportable{},
			interruptedReads: interruptedReadsChosen{},
			fixedNonFailures: []string{"Executed", "Rows_Affected", "Nothing_Failed", "Row_Ready", "Rows_Done", "No_Column_Failed", "Column_Failed", "Preparing_Statement", "Binding_Parameter", "Stepping_Statement"},
		},
	}
}

// findEngine returns the supported engine sqlc names, or an UnsupportedEngineError.
func findEngine(name string) mo.Result[databaseEngine] {
	names := []string{}
	for _, engine := range supportedEngines() {
		if engine.name == name {
			return mo.Ok(engine)
		}
		names = append(names, engine.name)
	}
	return mo.Err[databaseEngine](UnsupportedEngineError{Engine: name, Supported: names})
}

// postgresqlTypeKey is the type's schema-qualified name when sqlc gives a
// schema, such as pg_catalog.int8, and its bare name otherwise, such as text.
func postgresqlTypeKey(identifier *plugin.Identifier) string {
	return sdk.DataType(identifier)
}

// sqliteTypeKey is the declared type in lowercase without its size, so
// VARCHAR(20) is varchar. sqlc's SQLite engine already removes spaces, so
// DOUBLE PRECISION arrives as DOUBLEPRECISION.
func sqliteTypeKey(identifier *plugin.Identifier) string {
	declared, _, _ := strings.Cut(sdk.DataType(identifier), "(")
	return strings.ToLower(strings.TrimSpace(declared))
}
