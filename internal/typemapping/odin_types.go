package typemapping

import (
	"fmt"

	"github.com/samber/mo"
)

// UnmappableOdinTypeError is an Odin type with no helper pair for the engine.
type UnmappableOdinTypeError struct {
	Engine   string
	OdinType string
}

// Error names the type and the engine that has no helpers for it.
func (unmappable UnmappableOdinTypeError) Error() string {
	return fmt.Sprintf("Odin type %q has no read and write helpers for engine %s in internal/typemapping/sql_types.tsv", unmappable.OdinType, unmappable.Engine)
}

// AmbiguousOdinTypeError is two rows giving one Odin type different helpers.
type AmbiguousOdinTypeError struct {
	First  Mapping
	Second Mapping
}

// Error names the rows whose helper pairs disagree.
func (ambiguous AmbiguousOdinTypeError) Error() string {
	return fmt.Sprintf("Odin type %q has different read and write helpers for engine %s at SQL types %q and %q in internal/typemapping/sql_types.tsv", ambiguous.First.OdinType, ambiguous.First.Engine, ambiguous.First.SQLType, ambiguous.Second.SQLType)
}

// LookupOdin finds the helper pair for a declared Odin type. SQL synonyms can
// share it, but rows with different helper pairs cannot choose one by type alone.
func (table *Table) LookupOdin(engine string, odinType string) mo.Result[Mapping] {
	matches := []Mapping{}
	for _, mapping := range table.mappings {
		if mapping.Engine == engine && mapping.OdinType == odinType {
			matches = append(matches, mapping)
		}
	}
	if len(matches) == 0 {
		return mo.Err[Mapping](UnmappableOdinTypeError{Engine: engine, OdinType: odinType})
	}
	first := matches[0]
	for _, mapping := range matches[1:] {
		if mapping.ReadHelper != first.ReadHelper || mapping.WriteHelper != first.WriteHelper {
			return mo.Err[Mapping](AmbiguousOdinTypeError{First: first, Second: mapping})
		}
	}
	return mo.Ok(first)
}
