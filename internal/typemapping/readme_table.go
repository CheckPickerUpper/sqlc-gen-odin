package typemapping

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// ReadmeTableStart and ReadmeTableEnd mark the README section that holds the
// table rendered by MarkdownTable.
const (
	ReadmeTableStart = "<!-- type table start: generated from internal/typemapping/sql_types.tsv -->"
	ReadmeTableEnd   = "<!-- type table end -->"
)

// readmeRow is one line of the README table: every SQL type of one engine
// that shares an Odin type and its helpers.
type readmeRow struct {
	engine      string
	odinType    string
	readHelper  string
	writeHelper string
	sqlTypes    []string
}

// MarkdownTable renders the table for the README, one line per engine, Odin
// type and helper pair, listing the SQL types that map to it.
func MarkdownTable(table Table) string {
	rows := []readmeRow{}
	for _, mapping := range table.mappings {
		position := slices.IndexFunc(rows, func(row readmeRow) bool {
			return row.engine == mapping.Engine && row.odinType == mapping.OdinType && row.readHelper == mapping.ReadHelper && row.writeHelper == mapping.WriteHelper
		})
		if position < 0 {
			rows = append(rows, readmeRow{engine: mapping.Engine, odinType: mapping.OdinType, readHelper: mapping.ReadHelper, writeHelper: mapping.WriteHelper, sqlTypes: []string{}})
			position = len(rows) - 1
		}
		rows[position].sqlTypes = append(rows[position].sqlTypes, "`"+mapping.SQLType+"`")
	}
	slices.SortStableFunc(rows, func(left readmeRow, right readmeRow) int {
		return cmp.Or(cmp.Compare(left.engine, right.engine), cmp.Compare(left.odinType, right.odinType))
	})
	builder := strings.Builder{}
	builder.WriteString("| Engine | SQL types | Odin type | Read helper | Write helper |\n")
	builder.WriteString("|---|---|---|---|---|\n")
	for _, row := range rows {
		fmt.Fprintf(&builder, "| %s | %s | `%s` | `%s` | `%s` |\n", row.engine, strings.Join(row.sqlTypes, ", "), row.odinType, row.readHelper, row.writeHelper)
	}
	return builder.String()
}
