package generation_test

import (
	"github.com/CheckPickerUpper/outcome"
	"strings"
	"testing"

	"github.com/sqlc-dev/plugin-sdk-go/plugin"
	"gotest.tools/v3/assert"

	"github.com/CheckPickerUpper/sqlc-gen-odin/internal/generation"
	"github.com/CheckPickerUpper/sqlc-gen-odin/internal/typemapping"
)

// TestGenerateKeepsADeclarationWhenAParameterHasNoName checks that naming a
// parameter does not lose the source column that its declaration belongs to.
func TestGenerateKeepsADeclarationWhenAParameterHasNoName(t *testing.T) {
	column := queryColumn("", "float", &plugin.Identifier{Catalog: "", Schema: "", Name: "vectors"})
	column.OriginalName = "embedding"
	generateRequest := request(`{"package":"queries","binding_import":"bindings:sqlite3","column_types":{"vectors.embedding":"[]u8"}}`, []*plugin.Query{{
		Name: "InsertVector", Cmd: ":exec", Text: "INSERT INTO vectors (embedding) VALUES (?)", Filename: "query.sql",
		Params:  []*plugin.Parameter{{Number: 1, Column: column}},
		Columns: []*plugin.Column{}, Comments: []string{}, InsertIntoTable: nil,
	}}, nil)
	generateRequest.Settings.Engine = "sqlite"
	assert.NilError(t, outcome.Fold(generation.Generate(t.Context(), generateRequest),
		func(response *plugin.GenerateResponse) error {
			queryCode := ""
			for _, file := range response.GetFiles() {
				if file.GetName() == "query.sql.odin" {
					queryCode = string(file.GetContents())
				}
			}
			assert.Assert(t, strings.Contains(queryCode, "\tparameter_1: []u8,\n"), "query must take bytes, got:\n%s", queryCode)
			assert.Assert(t, strings.Contains(queryCode, "\twrite_bytes(&runner, 1, params.parameter_1)\n"), "query must bind a blob, got:\n%s", queryCode)
			return nil
		},
		func(cause error) error { return cause }))
}

// TestGenerateRefusesADistinctTypeItCannotImport checks that a distinct
// column type is refused, naming its entries, when its qualifier is a name
// the generated code already imports, when two entries import one qualifier
// from two paths, and when one distinct type is declared over two Odin types.
func TestGenerateRefusesADistinctTypeItCannotImport(t *testing.T) {
	cases := []struct {
		name        string
		columnTypes string
		want        error
	}{
		{
			name:        "a qualifier the generated code imports core:mem as",
			columnTypes: `{"authors.name":{"type":"mem.Name","import":"../kinds"}}`,
			want:        generation.ColumnTypeDeclarationError{Column: "authors.name", Cause: generation.DistinctTypeAliasError{Type: "mem.Name", Alias: "mem", Refusal: generation.AliasAlreadyImported{}}},
		},
		{
			name:        "one qualifier from two paths",
			columnTypes: `{"authors.name":{"type":"kinds.Name","import":"../kinds"},"authors.nickname":{"type":"kinds.Nickname","import":"../other_kinds"}}`,
			want:        generation.ColumnTypeDeclarationError{Column: "authors.nickname", Cause: generation.ImportPathsDisagreeError{Alias: "kinds", FirstColumn: "authors.name", FirstPath: "../kinds", SecondColumn: "authors.nickname", SecondPath: "../other_kinds"}},
		},
		{
			name:        "one distinct type over text and an integer",
			columnTypes: `{"authors.id":{"type":"kinds.Name","import":"../kinds"},"authors.name":{"type":"kinds.Name","import":"../kinds"}}`,
			want:        generation.ColumnTypeDeclarationError{Column: "authors.name", Cause: generation.DistinctTypeRepresentationsError{Type: "kinds.Name", FirstColumn: "authors.id", FirstRepresentation: "i64", SecondColumn: "authors.name", SecondRepresentation: "string"}},
		},
	}
	for _, refused := range cases {
		t.Run(refused.name, func(t *testing.T) {
			id := queryColumn("id", "bigint", &plugin.Identifier{Catalog: "", Schema: "", Name: "authors"})
			generateRequest := request(`{"package":"queries","binding_import":"bindings:odin-postgresql","column_types":`+refused.columnTypes+`}`,
				[]*plugin.Query{selectQuery(id, textColumn("name"), textColumn("nickname"))}, nil)
			assert.Assert(t, outcome.Fold(generation.Generate(t.Context(), generateRequest),
				func(*plugin.GenerateResponse) bool { return false },
				func(cause error) bool {
					assert.DeepEqual(t, cause, refused.want)
					return true
				}), "generation accepted a distinct type it cannot import")
		})
	}
}

// TestGenerateRefusesAVectorItCannotBind checks that an [N]f32 declaration is
// refused, naming the entry, for an engine with no vector form and for a
// length of zero, rather than typed from the column's own SQL type.
func TestGenerateRefusesAVectorItCannotBind(t *testing.T) {
	cases := []struct {
		name     string
		engine   string
		declared string
		want     error
	}{
		{
			name: "postgresql has no vector form", engine: "postgresql", declared: "[4]f32",
			want: generation.ColumnTypeDeclarationError{Column: "vectors.embedding", Cause: generation.UnsupportedVectorError{Engine: "postgresql", OdinType: "[4]f32"}},
		},
		{
			name: "a vector of no values", engine: "sqlite", declared: "[0]f32",
			want: generation.ColumnTypeDeclarationError{Column: "vectors.embedding", Cause: typemapping.UnmappableOdinTypeError{Engine: "sqlite", OdinType: "[0]f32"}},
		},
	}
	for _, refused := range cases {
		t.Run(refused.name, func(t *testing.T) {
			column := queryColumn("embedding", "float", &plugin.Identifier{Catalog: "", Schema: "", Name: "vectors"})
			generateRequest := request(`{"package":"queries","binding_import":"bindings:sqlite3","column_types":{"vectors.embedding":"`+refused.declared+`"}}`, []*plugin.Query{{
				Name: "InsertVector", Cmd: ":exec", Text: "INSERT INTO vectors (embedding) VALUES (?)", Filename: "query.sql",
				Params:  []*plugin.Parameter{{Number: 1, Column: column}},
				Columns: []*plugin.Column{}, Comments: []string{}, InsertIntoTable: nil,
			}}, nil)
			generateRequest.Settings.Engine = refused.engine
			assert.Assert(t, outcome.Fold(generation.Generate(t.Context(), generateRequest),
				func(*plugin.GenerateResponse) bool { return false },
				func(cause error) bool {
					assert.DeepEqual(t, cause, refused.want)
					return true
				}), "generation accepted a vector it cannot bind")
		})
	}
}
