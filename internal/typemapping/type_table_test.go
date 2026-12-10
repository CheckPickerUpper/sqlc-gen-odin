package typemapping_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/samber/mo"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/golden"

	"github.com/CheckPickerUpper/sqlc-gen-odin/internal/typemapping"
)

// header is the first row every table file starts with.
const header = "engine\tsql_type\todin_type\tread\twrite\n"

// TestParseRefusesBrokenRows checks each way a table row can break the
// one-row-per-type rule, and that a well-formed neighbour parses.
func TestParseRefusesBrokenRows(t *testing.T) {
	cases := []struct {
		name   string
		rows   string
		reason string
	}{
		{name: "duplicate type", rows: "sqlite\ttext\tstring\tread_text\twrite_text\nsqlite\ttext\tstring\tread_text\twrite_text\n", reason: "must sort after"},
		{name: "out of order", rows: "sqlite\ttext\tstring\tread_text\twrite_text\nsqlite\tblob\t[]u8\tread_bytes\twrite_bytes\n", reason: "must sort after"},
		{name: "empty cell", rows: "sqlite\ttext\tstring\t\twrite_text\n", reason: "every cell must be filled"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Assert(t, mo.Fold(typemapping.Parse(strings.NewReader(header+testCase.rows)),
				func(typemapping.Table) bool { return false },
				func(parseError error) bool {
					rowError := typemapping.RowError{Line: 0, Reason: ""}
					assert.Assert(t, errors.As(parseError, &rowError), "want a RowError, got %v", parseError)
					assert.ErrorContains(t, rowError, testCase.reason)
					return true
				}), "parsing succeeded")
		})
	}
	assert.NilError(t, mo.Fold(typemapping.Parse(strings.NewReader(header+"sqlite\tblob\t[]u8\tread_bytes\twrite_bytes\nsqlite\ttext\tstring\tread_text\twrite_text\n")),
		func(table typemapping.Table) error {
			return mo.Fold(table.Lookup("sqlite", "text"),
				func(mapping typemapping.Mapping) error {
					assert.Equal(t, mapping.OdinType, "string")
					return nil
				},
				func(cause error) error { return cause })
		},
		func(cause error) error { return cause }))
}

// TestLookupNamesTheUnmappableType checks that a missing type is an
// UnmappableTypeError carrying the engine and the type.
func TestLookupNamesTheUnmappableType(t *testing.T) {
	assert.NilError(t, mo.Fold(typemapping.Load(),
		func(table typemapping.Table) error {
			assert.Assert(t, mo.Fold(table.Lookup("postgresql", "timestamptz"),
				func(typemapping.Mapping) bool { return false },
				func(lookupError error) bool {
					assert.DeepEqual(t, lookupError, typemapping.UnmappableTypeError{Engine: "postgresql", SQLType: "timestamptz"})
					return true
				}), "lookup succeeded")
			return nil
		},
		func(cause error) error { return cause }))
}

// TestReadmeTableMatchesTypeTable checks that the README's type table is the
// one rendered from sql_types.tsv. Run with -update to rewrite it.
func TestReadmeTableMatchesTypeTable(t *testing.T) {
	assert.NilError(t, mo.Fold(typemapping.Load(),
		func(table typemapping.Table) error {
			readmePath := filepath.Join("..", "..", "README.md")
			readme, readError := os.ReadFile(readmePath)
			assert.NilError(t, readError)
			before, rest, foundStart := strings.Cut(string(readme), typemapping.ReadmeTableStart)
			assert.Assert(t, foundStart, "README.md has no %q marker", typemapping.ReadmeTableStart)
			current, after, foundEnd := strings.Cut(rest, typemapping.ReadmeTableEnd)
			assert.Assert(t, foundEnd, "README.md has no %q marker", typemapping.ReadmeTableEnd)
			rendered := "\n" + typemapping.MarkdownTable(table)
			if golden.FlagUpdate() {
				updated := before + typemapping.ReadmeTableStart + rendered + typemapping.ReadmeTableEnd + after
				assert.NilError(t, os.WriteFile(readmePath, []byte(updated), 0o644))
				current = rendered
			}
			assert.Equal(t, current, rendered, "README.md's type table differs from sql_types.tsv; run the tests with -update")
			return nil
		},
		func(cause error) error { return cause }))
}
