// Package typemapping owns the one table that maps each SQL type of each
// engine to its Odin type and to the generated helpers that read and write it.
package typemapping

import (
	"cmp"
	_ "embed"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/samber/mo"
)

//go:embed sql_types.tsv
var embeddedTable string

// tableHeader is the exact first row the table file must start with.
func tableHeader() []string {
	return []string{"engine", "sql_type", "odin_type", "read", "write"}
}

// Mapping is one SQL type of one engine, its Odin type, and the names of the
// generated helpers that read a column of it and write a parameter of it.
type Mapping struct {
	Engine      string
	SQLType     string
	OdinType    string
	ReadHelper  string
	WriteHelper string
}

// mappingKey identifies a mapping by engine and SQL type.
type mappingKey struct {
	engine  string
	sqlType string
}

// Table is every mapping, in file order, indexed by engine and SQL type.
type Table struct {
	mappings []Mapping
	index    map[mappingKey]Mapping
}

// UnmappableTypeError is a SQL type the table has no row for.
type UnmappableTypeError struct {
	Engine  string
	SQLType string
}

// Error names the engine and the SQL type that has no Odin type.
func (unmappable UnmappableTypeError) Error() string {
	return fmt.Sprintf("SQL type %q has no Odin type for engine %s; add a row to internal/typemapping/sql_types.tsv", unmappable.SQLType, unmappable.Engine)
}

// RowError is a row of the table file that cannot be read, with its line number.
type RowError struct {
	Line   int
	Reason string
}

// Error names the line and why it was refused.
func (rowError RowError) Error() string {
	return fmt.Sprintf("sql_types.tsv line %d: %s", rowError.Line, rowError.Reason)
}

// Load reads the table embedded in the plugin.
func Load() mo.Result[Table] {
	return Parse(strings.NewReader(embeddedTable))
}

// Parse reads a table file: a header row, then one row per mapping sorted by
// engine and SQL type, with no duplicates and no empty cell.
func Parse(source io.Reader) mo.Result[Table] {
	reader := csv.NewReader(source)
	reader.Comma = '\t'
	reader.FieldsPerRecord = len(tableHeader())
	reader.ReuseRecord = false
	return mo.Fold(mo.TupleToResult(reader.Read()),
		func(header []string) mo.Result[Table] {
			if !slices.Equal(header, tableHeader()) {
				return mo.Err[Table](RowError{Line: 1, Reason: fmt.Sprintf("header is %q, want %q", header, tableHeader())})
			}
			return readMappings(reader)
		},
		func(headerError error) mo.Result[Table] {
			return mo.Err[Table](fmt.Errorf("sql_types.tsv header: %w", headerError))
		})
}

// readMappings reads each row in order and stops at the first unreadable or invalid row.
func readMappings(reader *csv.Reader) mo.Result[Table] {
	table := Table{mappings: []Mapping{}, index: map[mappingKey]Mapping{}}
	outcome := mo.Ok(table)
	for {
		if !mo.Fold(mo.TupleToResult(reader.Read()),
			func(record []string) bool {
				line, _ := reader.FieldPos(0)
				mapping := Mapping{Engine: record[0], SQLType: record[1], OdinType: record[2], ReadHelper: record[3], WriteHelper: record[4]}
				return mo.Fold(mo.EmptyableToOption(table.append(mapping, line)),
					func(appendError error) bool {
						outcome = mo.Err[Table](appendError)
						return false
					},
					func(error) bool { return true })
			},
			func(readError error) bool {
				if errors.Is(readError, io.EOF) {
					outcome = mo.Ok(table)
					return false
				}
				outcome = mo.Err[Table](fmt.Errorf("sql_types.tsv: %w", readError))
				return false
			}) {
			return outcome
		}
	}
}

// append adds a mapping after checking it is complete and sorts after the previous row.
func (table *Table) append(mapping Mapping, line int) error {
	if slices.Contains([]string{mapping.Engine, mapping.SQLType, mapping.OdinType, mapping.ReadHelper, mapping.WriteHelper}, "") {
		return RowError{Line: line, Reason: "every cell must be filled"}
	}
	if count := len(table.mappings); count > 0 {
		previous := table.mappings[count-1]
		if compareMappings(previous, mapping) >= 0 {
			return RowError{Line: line, Reason: fmt.Sprintf("%s %q must sort after %s %q, by engine then SQL type, with no duplicates", mapping.Engine, mapping.SQLType, previous.Engine, previous.SQLType)}
		}
	}
	table.mappings = append(table.mappings, mapping)
	table.index[mappingKey{engine: mapping.Engine, sqlType: mapping.SQLType}] = mapping
	return nil
}

// compareMappings orders mappings by engine, then by SQL type.
func compareMappings(left Mapping, right Mapping) int {
	return cmp.Or(cmp.Compare(left.Engine, right.Engine), cmp.Compare(left.SQLType, right.SQLType))
}

// Lookup finds the mapping for a SQL type of an engine, or an UnmappableTypeError.
func (table *Table) Lookup(engine string, sqlType string) mo.Result[Mapping] {
	mapping, found := table.index[mappingKey{engine: engine, sqlType: sqlType}]
	return mo.Fold(mo.TupleToOption(mapping, found), mo.Ok[Mapping],
		func(error) mo.Result[Mapping] {
			return mo.Err[Mapping](UnmappableTypeError{Engine: engine, SQLType: sqlType})
		})
}

// Mappings is every mapping in table order.
func (table *Table) Mappings() []Mapping {
	return slices.Clone(table.mappings)
}
