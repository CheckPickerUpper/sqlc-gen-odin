package generation_test

import (
	"encoding/json"
	"errors"
	"github.com/CheckPickerUpper/outcome"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/samber/mo"
	"github.com/sqlc-dev/plugin-sdk-go/plugin"
	"gotest.tools/v3/assert"

	"github.com/CheckPickerUpper/sqlc-gen-odin/internal/generation"
)

// postgresqlOptions are plugin options naming a binding import.
const postgresqlOptions = `{"package": "queries", "binding_import": "bindings:odin-postgresql"}`

// queryColumn is a NOT NULL column as sqlc reports it, with every boundary field explicit.
func queryColumn(name string, sqlType string, table *plugin.Identifier) *plugin.Column {
	return &plugin.Column{
		Name: name, NotNull: true, IsArray: false, Comment: "", Length: 0,
		IsNamedParam: false, IsFuncCall: false, Scope: "", Table: table, TableAlias: "",
		Type:        &plugin.Identifier{Catalog: "", Schema: "", Name: sqlType},
		IsSqlcSlice: false, EmbedTable: nil, OriginalName: "", Unsigned: false, ArrayDims: 0,
	}
}

// textColumn is a NOT NULL text column of the authors table, as sqlc reports it.
func textColumn(name string) *plugin.Column {
	return queryColumn(name, "text", &plugin.Identifier{Catalog: "", Schema: "", Name: "authors"})
}

// expressionColumn is a NOT NULL bigint column computed by an expression, with no table.
func expressionColumn(name string) *plugin.Column {
	return queryColumn(name, "bigint", nil)
}

// request is a PostgreSQL generate request for the queries and enums given.
func request(options string, queries []*plugin.Query, enums []*plugin.Enum) *plugin.GenerateRequest {
	return &plugin.GenerateRequest{
		Settings: &plugin.Settings{
			Version: "", Engine: "postgresql", Schema: []string{}, Queries: []string{},
			Codegen: &plugin.Codegen{Out: "queries", Plugin: "", Options: []byte{}, Env: []string{}, Process: nil, Wasm: nil},
		},
		Catalog: &plugin.Catalog{Comment: "", DefaultSchema: "public", Name: "", Schemas: []*plugin.Schema{
			{Comment: "", Name: "public", Tables: []*plugin.Table{}, Enums: enums, CompositeTypes: []*plugin.CompositeType{}},
		}},
		Queries:       queries,
		SqlcVersion:   "v1.31.1",
		PluginOptions: []byte(options),
		GlobalOptions: []byte{},
	}
}

// selectQuery is a :one query returning the columns given.
func selectQuery(columns ...*plugin.Column) *plugin.Query {
	return &plugin.Query{
		Name: "GetThing", Cmd: ":one", Text: "SELECT 1", Filename: "query.sql",
		Columns: columns, Params: []*plugin.Parameter{}, Comments: []string{}, InsertIntoTable: nil,
	}
}

// hasErrorType reports whether the refusal contains the error type a case expects.
func hasErrorType[T error](cause error) bool {
	_, matches := errors.AsType[T](cause)
	return matches
}

// TestGenerateRefusesWhatOdinCannotSpell checks that each request whose
// Odin would not compile, or would silently mean something else, fails
// generation with an error naming the cause, and that a well-formed
// neighbour generates.
func TestGenerateRefusesWhatOdinCannotSpell(t *testing.T) {
	unsupportedEngine := request(postgresqlOptions, []*plugin.Query{}, []*plugin.Enum{})
	unsupportedEngine.Settings.Engine = "mysql"
	sqliteEnum := request(`{"package": "queries", "binding_import": "bindings:sqlite3"}`, []*plugin.Query{selectQuery(textColumn("name"))}, []*plugin.Enum{{Name: "status", Vals: []string{"open"}, Comment: ""}})
	sqliteEnum.Settings.Engine = "sqlite"
	postgresqlRuntimeImport := request(`{"package": "queries", "binding_import": "bindings:odin-postgresql", "runtime_import": "shared:queries/library"}`, []*plugin.Query{selectQuery(textColumn("name"))}, nil)
	sqliteRuntimeImport := func(runtimeImport string) *plugin.GenerateRequest {
		runtimeImportRequest := request(`{"package": "queries", "binding_import": "bindings:sqlite3", "runtime_import": "`+runtimeImport+`"}`, []*plugin.Query{selectQuery(textColumn("name"))}, nil)
		runtimeImportRequest.Settings.Engine = "sqlite"
		return runtimeImportRequest
	}
	returnRowsCodes := map[string]string{
		"Query_Error": "LB-1001", "Sqlite_Error": "LB-1002", "Column_Count_Mismatch": "LB-1003", "Row_Not_Found": "LB-1004",
		"Column_Storage_Mismatch": "LB-1005", "Column_Text_Unreadable": "LB-1006", "Column_Integer_Unreadable": "LB-1007",
		"Allocation_Failure": "LB-1008", "Reading_Interrupted": "LB-1009", "Column_Read_Failed": "LB-1010",
	}
	returnRowsMessages := map[string]string{}
	for failure := range returnRowsCodes {
		returnRowsMessages[failure] = "The library could not be read."
	}
	without := func(given map[string]string, name string) map[string]string {
		left := maps.Clone(given)
		delete(left, name)
		return left
	}
	with := func(given map[string]string, name string, entry string) map[string]string {
		added := maps.Clone(given)
		added[name] = entry
		return added
	}
	failureOptionsRequest := func(options map[string]any) *plugin.GenerateRequest {
		options["package"] = "queries"
		options["binding_import"] = "bindings:sqlite3"
		encoded := mo.Fold(mo.TupleToResult(json.Marshal(options)),
			func(encoded []byte) string { return string(encoded) },
			func(encodeError error) string { return encodeError.Error() })
		optionsRequest := request(encoded, []*plugin.Query{selectQuery(textColumn("name"))}, nil)
		optionsRequest.Settings.Engine = "sqlite"
		return optionsRequest
	}
	refusedMismatch := func(codes generation.FailureOptionCoverage, messages generation.FailureOptionCoverage) func(error) bool {
		return func(cause error) bool {
			mismatch, isMismatch := errors.AsType[generation.FailureOptionsMismatchError](cause)
			return isMismatch && mismatch.Engine == "sqlite" &&
				mismatch.Codes.Option == codes.Option && slices.Equal(mismatch.Codes.Missing, codes.Missing) && slices.Equal(mismatch.Codes.Unknown, codes.Unknown) &&
				mismatch.Messages.Option == messages.Option && slices.Equal(mismatch.Messages.Missing, messages.Missing) && slices.Equal(mismatch.Messages.Unknown, messages.Unknown) &&
				strings.Contains(cause.Error(), `"error_messages"`)
		}
	}
	covered := func(option string) generation.FailureOptionCoverage {
		return generation.FailureOptionCoverage{Option: option, Missing: []string{}, Unknown: []string{}}
	}
	refusedRuntimeImport := func(options ...string) func(error) bool {
		return func(cause error) bool {
			conflict, isConflict := errors.AsType[generation.RuntimeImportWithFailureOptionsError](cause)
			named := strings.Contains(cause.Error(), `"runtime_import"`)
			for _, option := range options {
				named = named && strings.Contains(cause.Error(), `"`+option+`"`)
			}
			return isConflict && conflict.RuntimeImport == "shared:queries/library" && slices.Equal(conflict.Options, options) && named
		}
	}
	runtimeUsesErrorCodesAlone := func(runtimeUsesErrorCodes string) *plugin.GenerateRequest {
		aloneRequest := request(`{"package": "queries", "binding_import": "bindings:sqlite3", "runtime_uses_error_codes": `+runtimeUsesErrorCodes+`}`, []*plugin.Query{selectQuery(textColumn("name"))}, nil)
		aloneRequest.Settings.Engine = "sqlite"
		return aloneRequest
	}
	refusedAlone := func(runtimeUsesErrorCodes bool) func(error) bool {
		return func(cause error) bool {
			refused, isRefused := errors.AsType[generation.RuntimeUsesErrorCodesWithoutRuntimeImportError](cause)
			return isRefused && refused == generation.RuntimeUsesErrorCodesWithoutRuntimeImportError{Package: "queries", RuntimeUsesErrorCodes: runtimeUsesErrorCodes}
		}
	}
	refusedAlias := func(runtimeImport string, alias string, refusal generation.RuntimeImportAliasRefusal) func(error) bool {
		return func(cause error) bool {
			refused, isRefused := errors.AsType[generation.RuntimeImportAliasError](cause)
			return isRefused && refused == generation.RuntimeImportAliasError{Path: runtimeImport, Alias: alias, Refusal: refusal}
		}
	}
	sqliteRequest := func(options string) *plugin.GenerateRequest {
		optionsRequest := request(options, []*plugin.Query{selectQuery(textColumn("name"))}, nil)
		optionsRequest.Settings.Engine = "sqlite"
		return optionsRequest
	}
	cases := []struct {
		name    string
		request *plugin.GenerateRequest
		want    func(error) bool
	}{
		{
			name:    "unsupported engine",
			request: unsupportedEngine,
			want:    hasErrorType[generation.UnsupportedEngineError],
		},
		{
			name:    "missing binding import",
			request: request(`{"package": "queries"}`, []*plugin.Query{selectQuery(textColumn("name"))}, nil),
			want:    hasErrorType[generation.MissingOptionError],
		},
		{
			name:    "column named after an Odin keyword",
			request: request(postgresqlOptions, []*plugin.Query{selectQuery(textColumn("context"))}, nil),
			want:    hasErrorType[generation.InvalidNameError],
		},
		{
			name:    "two expression columns with one name",
			request: request(postgresqlOptions, []*plugin.Query{selectQuery(expressionColumn("count"), expressionColumn("count"))}, nil),
			want:    hasErrorType[generation.DuplicateFieldError],
		},
		{
			name: "command without a template",
			request: request(postgresqlOptions, []*plugin.Query{
				{
					Name: "CopyAuthors", Cmd: ":copyfrom", Text: "INSERT INTO authors (name) VALUES ($1)", Filename: "query.sql",
					Params:  []*plugin.Parameter{{Number: 1, Column: textColumn("name")}},
					Columns: []*plugin.Column{}, Comments: []string{}, InsertIntoTable: nil,
				},
			}, nil),
			want: hasErrorType[generation.UnsupportedCommandError],
		},
		{
			name:    "enum values that become one member",
			request: request(postgresqlOptions, []*plugin.Query{selectQuery(textColumn("name"))}, []*plugin.Enum{{Name: "status", Vals: []string{"in-review", "in_review"}, Comment: ""}}),
			want:    hasErrorType[generation.DuplicateEnumMemberError],
		},
		{
			name:    "enum without values",
			request: request(postgresqlOptions, []*plugin.Query{selectQuery(textColumn("name"))}, []*plugin.Enum{{Name: "status", Vals: []string{}, Comment: ""}}),
			want:    hasErrorType[generation.EmptyEnumError],
		},
		{
			name: "query named after the destroy_result group, beside a test-only query file",
			request: request(postgresqlOptions, []*plugin.Query{
				{Name: "DestroyResult", Cmd: ":exec", Text: "SELECT 1", Filename: "query.sql", Columns: []*plugin.Column{}, Params: []*plugin.Parameter{}, Comments: []string{}, InsertIntoTable: nil},
				{Name: "SeedAuthors", Cmd: ":exec", Text: "SELECT 1", Filename: "fixtures_test.sql", Columns: []*plugin.Column{}, Params: []*plugin.Parameter{}, Comments: []string{}, InsertIntoTable: nil},
			}, nil),
			want: hasErrorType[generation.InvalidNameError],
		},
		{
			name: "query and enum that declare one name",
			request: request(postgresqlOptions, []*plugin.Query{
				{Name: "Status", Cmd: ":exec", Text: "SELECT 1", Filename: "query.sql", Columns: []*plugin.Column{}, Params: []*plugin.Parameter{}, Comments: []string{}, InsertIntoTable: nil},
			}, []*plugin.Enum{{Name: "status_result", Vals: []string{"open"}, Comment: ""}}),
			want: hasErrorType[generation.DuplicateDeclarationError],
		},
		{
			// sqlc's SQLite engine never reports an enum, so the plugin has no
			// Odin to write for one, and a catalog that carries one is refused.
			name:    "enum in a SQLite catalog",
			request: sqliteEnum,
			want: func(cause error) bool {
				unsupported, isUnsupported := errors.AsType[generation.UnsupportedEnumError](cause)
				return isUnsupported && unsupported == generation.UnsupportedEnumError{Engine: "sqlite", Enum: "status"}
			},
		},
		{
			// The PostgreSQL templates name their runtime unqualified, so a
			// PostgreSQL block always writes its own.
			name:    "runtime_import on a PostgreSQL block",
			request: postgresqlRuntimeImport,
			want: func(cause error) bool {
				unsupported, isUnsupported := errors.AsType[generation.UnsupportedRuntimeImportError](cause)
				return isUnsupported && unsupported == generation.UnsupportedRuntimeImportError{Engine: "postgresql"}
			},
		},
		{
			name:    "runtime_import named like the binding package",
			request: sqliteRuntimeImport("shared:queries/sqlite3"),
			want:    refusedAlias("shared:queries/sqlite3", "sqlite3", generation.AliasAlreadyImported{}),
		},
		{
			name:    "runtime_import named like a core package",
			request: sqliteRuntimeImport("shared:strings"),
			want:    refusedAlias("shared:strings", "strings", generation.AliasAlreadyImported{}),
		},
		{
			name:    "runtime_import whose last element is no Odin identifier",
			request: sqliteRuntimeImport("shared:queries/shared-library"),
			want:    refusedAlias("shared:queries/shared-library", "shared-library", generation.AliasNotIdentifier{}),
		},
		{
			// A block with runtime_import declares no failure of its own, so
			// error codes on it would mark nothing the owner has not marked.
			name:    "runtime_import beside error_codes",
			request: failureOptionsRequest(map[string]any{"runtime_import": "shared:queries/library", "error_codes": returnRowsCodes}),
			want:    refusedRuntimeImport("error_codes"),
		},
		{
			// The imported package's block declares the failures, so a
			// message here would be written on nothing.
			name:    "runtime_import beside error_messages",
			request: failureOptionsRequest(map[string]any{"runtime_import": "shared:queries/library", "error_messages": returnRowsMessages}),
			want:    refusedRuntimeImport("error_messages"),
		},
		{
			// The imported package declares Query_Error, so its block names
			// the type of a query's name.
			name:    "runtime_import beside query_name_type",
			request: failureOptionsRequest(map[string]any{"runtime_import": "shared:queries/library", "query_name_type": map[string]string{"type": "kinds.Query_Name", "import": "../kinds"}}),
			want:    refusedRuntimeImport("query_name_type"),
		},
		{
			name:    "query_name_type whose qualifier is the binding's",
			request: failureOptionsRequest(map[string]any{"query_name_type": map[string]string{"type": "sqlite3.Query_Name", "import": "../kinds"}}),
			want: func(cause error) bool {
				refused, isRefused := errors.AsType[generation.QueryNameTypeError](cause)
				aliasRefused, isAliasRefused := errors.AsType[generation.DistinctTypeAliasError](cause)
				return isRefused && isAliasRefused && aliasRefused == generation.DistinctTypeAliasError{Type: "sqlite3.Query_Name", Alias: "sqlite3", Refusal: generation.AliasAlreadyImported{}} &&
					strings.Contains(refused.Error(), `"query_name_type"`)
			},
		},
		{
			// One qualifier imported from two paths would be two imports of
			// one name in a file that names both types.
			name: "query_name_type importing a column type's qualifier from another path",
			request: failureOptionsRequest(map[string]any{
				"column_types":    map[string]any{"authors.name": map[string]string{"type": "kinds.Author_Name", "import": "../kinds"}},
				"query_name_type": map[string]string{"type": "kinds.Query_Name", "import": "../other_kinds"},
			}),
			want: func(cause error) bool {
				disagree, isDisagree := errors.AsType[generation.QueryNameImportDisagreeError](cause)
				return isDisagree && disagree == generation.QueryNameImportDisagreeError{Alias: "kinds", Column: "authors.name", ColumnPath: "../kinds", QueryNamePath: "../other_kinds"}
			},
		},
		{
			// A failure with a code must also carry a message.
			name:    "a failure with a code and no message",
			request: failureOptionsRequest(map[string]any{"error_codes": returnRowsCodes, "error_messages": without(returnRowsMessages, "Row_Not_Found")}),
			want: refusedMismatch(covered("error_codes"),
				generation.FailureOptionCoverage{Option: "error_messages", Missing: []string{"Row_Not_Found"}, Unknown: []string{}}),
		},
		{
			// Messages are accepted only on failures that carry codes.
			name:    "messages on a block that gives no codes",
			request: failureOptionsRequest(map[string]any{"error_messages": returnRowsMessages}),
			want: refusedMismatch(generation.FailureOptionCoverage{Option: "error_codes", Missing: []string{
				"Query_Error", "Reading_Interrupted", "Sqlite_Error", "Column_Count_Mismatch", "Row_Not_Found", "Column_Storage_Mismatch",
				"Column_Text_Unreadable", "Column_Integer_Unreadable", "Allocation_Failure", "Column_Read_Failed",
			}, Unknown: []string{}}, covered("error_messages")),
		},
		{
			name:    "a message for a name that is no failure",
			request: failureOptionsRequest(map[string]any{"error_codes": returnRowsCodes, "error_messages": with(returnRowsMessages, "Row_Not_Founds", "No row came back.")}),
			want: refusedMismatch(covered("error_codes"),
				generation.FailureOptionCoverage{Option: "error_messages", Missing: []string{}, Unknown: []string{"Row_Not_Founds"}}),
		},
		{
			// A line break would end the comment the message is written in,
			// and the rest of the message would be read as code.
			name:    "a message that holds a line break",
			request: failureOptionsRequest(map[string]any{"error_codes": returnRowsCodes, "error_messages": with(returnRowsMessages, "Row_Not_Found", "No row came back.\nRow_Not_Found :: struct {}")}),
			want: func(cause error) bool {
				lineBreak, isLineBreak := errors.AsType[generation.ErrorMessageLineBreakError](cause)
				return isLineBreak && lineBreak == generation.ErrorMessageLineBreakError{Failure: "Row_Not_Found", Message: "No row came back.\nRow_Not_Found :: struct {}"} &&
					strings.Contains(cause.Error(), `"error_messages"`)
			},
		},
		{
			// The option says what the imported runtime holds, so a block that
			// imports none has nothing for it to describe, whichever value it takes.
			name:    "runtime_uses_error_codes true on a block with no runtime_import",
			request: runtimeUsesErrorCodesAlone("true"),
			want:    refusedAlone(true),
		},
		{
			name:    "runtime_uses_error_codes false on a block with no runtime_import",
			request: runtimeUsesErrorCodesAlone("false"),
			want:    refusedAlone(false),
		},
		{
			name:    "interrupted_reads that names no behaviour",
			request: sqliteRequest(`{"package": "queries", "binding_import": "bindings:sqlite3", "interrupted_reads": "keep_rows"}`),
			want: func(cause error) bool {
				unknown, isUnknown := errors.AsType[generation.UnknownInterruptedReadsError](cause)
				return isUnknown && unknown.Value == "keep_rows" && slices.Equal(unknown.Accepted, []string{"return_rows", "count_rows"})
			},
		},
		{
			// A PostgreSQL query that fails part way leaves its copies to the
			// caller's arena, so the option would change nothing there.
			name:    "interrupted_reads on a PostgreSQL block",
			request: request(`{"package": "queries", "binding_import": "bindings:odin-postgresql", "interrupted_reads": "count_rows"}`, []*plugin.Query{selectQuery(textColumn("name"))}, nil),
			want: func(cause error) bool {
				unsupported, isUnsupported := errors.AsType[generation.UnsupportedInterruptedReadsError](cause)
				return isUnsupported && unsupported == generation.UnsupportedInterruptedReadsError{Engine: "postgresql", Value: "count_rows"}
			},
		},
		{
			// count_rows reports a read that stops part way as Read_Stopped,
			// so v0.2.0's codes, which name Reading_Interrupted, no longer fit.
			name:    "count_rows beside the error codes of return_rows",
			request: failureOptionsRequest(map[string]any{"interrupted_reads": "count_rows", "error_codes": returnRowsCodes, "error_messages": returnRowsMessages}),
			want: refusedMismatch(generation.FailureOptionCoverage{Option: "error_codes", Missing: []string{"Read_Stopped"}, Unknown: []string{"Reading_Interrupted"}},
				generation.FailureOptionCoverage{Option: "error_messages", Missing: []string{"Read_Stopped"}, Unknown: []string{"Reading_Interrupted"}}),
		},
		{
			name:    "runtime_import named like an Odin keyword",
			request: sqliteRuntimeImport("shared:queries/context"),
			want:    refusedAlias("shared:queries/context", "context", generation.AliasIsKeyword{}),
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Assert(t, outcome.Fold(generation.Generate(t.Context(), testCase.request),
				func(*plugin.GenerateResponse) bool { return false },
				func(generateError error) bool {
					assert.ErrorType(t, generateError, testCase.want)
					if unsupported, isUnsupported := errors.AsType[generation.UnsupportedCommandError](generateError); isUnsupported {
						assert.DeepEqual(t, unsupported.Supported, []string{"exec", "execrows", "many", "one"})
					}
					return true
				}), "generation succeeded")
		})
	}
	assert.NilError(t, outcome.Fold(generation.Generate(t.Context(), request(postgresqlOptions, []*plugin.Query{selectQuery(textColumn("name"), expressionColumn("count"))}, nil)),
		func(response *plugin.GenerateResponse) error {
			assert.Assert(t, len(response.GetFiles()) > 0)
			return nil
		},
		func(cause error) error { return cause }))
}
