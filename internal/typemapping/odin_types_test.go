package typemapping_test

import (
	"strings"
	"testing"

	"github.com/samber/mo"
	"gotest.tools/v3/assert"

	"github.com/CheckPickerUpper/sqlc-gen-odin/internal/typemapping"
)

// TestLookupOdinUsesOnlyTheEnginesHelpers checks that a helper in another
// engine does not make a declaration usable, and that SQL synonyms agree.
func TestLookupOdinUsesOnlyTheEnginesHelpers(t *testing.T) {
	assert.NilError(t, mo.Fold(typemapping.Parse(strings.NewReader(header+
		"postgresql\tfloat4\tf32\tread_f32\twrite_f32\n"+
		"sqlite\tblob\t[]u8\tread_bytes\twrite_bytes\n"+
		"sqlite\tvarbinary\t[]u8\tread_bytes\twrite_bytes\n")),
		func(table typemapping.Table) error {
			assert.NilError(t, mo.Fold(table.LookupOdin("sqlite", "[]u8"),
				func(mapping typemapping.Mapping) error {
					assert.DeepEqual(t, mapping, typemapping.Mapping{Engine: "sqlite", SQLType: "blob", OdinType: "[]u8", ReadHelper: "read_bytes", WriteHelper: "write_bytes"})
					return nil
				},
				func(cause error) error { return cause }))
			assert.Assert(t, mo.Fold(table.LookupOdin("sqlite", "f32"),
				func(typemapping.Mapping) bool { return false },
				func(lookupError error) bool {
					assert.DeepEqual(t, lookupError, typemapping.UnmappableOdinTypeError{Engine: "sqlite", OdinType: "f32"})
					return true
				}), "lookup succeeded for an Odin type only mapped by another engine")
			return nil
		},
		func(cause error) error { return cause }))
}

// TestLookupOdinRefusesConflictingHelpers checks that a declaration cannot
// choose one of two read or write helpers just by naming their shared Odin type.
func TestLookupOdinRefusesConflictingHelpers(t *testing.T) {
	for _, helpers := range []struct{ read, write string }{
		{read: "read_vector", write: "write_bytes"},
		{read: "read_bytes", write: "write_vector"},
	} {
		t.Run(helpers.read+"/"+helpers.write, func(t *testing.T) {
			assert.NilError(t, mo.Fold(typemapping.Parse(strings.NewReader(header+
				"sqlite\tblob\t[]u8\tread_bytes\twrite_bytes\n"+
				"sqlite\tvector\t[]u8\t"+helpers.read+"\t"+helpers.write+"\n")),
				func(table typemapping.Table) error {
					assert.Assert(t, mo.Fold(table.LookupOdin("sqlite", "[]u8"),
						func(typemapping.Mapping) bool { return false },
						func(lookupError error) bool {
							assert.DeepEqual(t, lookupError, typemapping.AmbiguousOdinTypeError{
								First:  typemapping.Mapping{Engine: "sqlite", SQLType: "blob", OdinType: "[]u8", ReadHelper: "read_bytes", WriteHelper: "write_bytes"},
								Second: typemapping.Mapping{Engine: "sqlite", SQLType: "vector", OdinType: "[]u8", ReadHelper: helpers.read, WriteHelper: helpers.write},
							})
							return true
						}), "lookup succeeded for conflicting helper pairs")
					return nil
				},
				func(cause error) error { return cause }))
		})
	}
}
