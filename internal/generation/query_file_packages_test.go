package generation_test

import (
	"strings"
	"testing"

	"github.com/CheckPickerUpper/outcome"
	"github.com/sqlc-dev/plugin-sdk-go/plugin"
	"gotest.tools/v3/assert"

	"github.com/CheckPickerUpper/sqlc-gen-odin/internal/generation"
)

func TestGenerateKeepsEachQueryFileInItsOwnPackage(t *testing.T) {
	reading := selectQuery(queryColumn("title", "text", nil))
	reading.Name = "ReadTitle"
	reading.Filename = "titles.sql"
	counting := selectQuery(queryColumn("total", "integer", nil))
	counting.Name = "CountPages"
	counting.Filename = "pages.sql"
	split := request(`{"package":"queries","binding_import":"bindings:sqlite3","package_per_file":true}`, []*plugin.Query{reading, counting}, []*plugin.Enum{})
	split.Settings.Engine = "sqlite"

	assert.NilError(t, outcome.Fold(generation.Generate(t.Context(), split),
		func(response *plugin.GenerateResponse) error {
			contents := map[string]string{}
			names := []string{}
			for _, file := range response.GetFiles() {
				contents[file.GetName()] = string(file.GetContents())
				names = append(names, file.GetName())
			}
			titles, titlesFound := contents["titles_queries/titles.sql.odin"]
			pages, pagesFound := contents["pages_queries/pages.sql.odin"]
			runtime, runtimeFound := contents["query_runtime.odin"]
			assert.Assert(t, titlesFound && pagesFound && runtimeFound, "generated files: %v", names)
			assert.Assert(t, strings.Contains(titles, "package titles_queries") && strings.Contains(titles, `import queries ".."`))
			assert.Assert(t, strings.Contains(pages, "package pages_queries") && strings.Contains(pages, "queries.Query_Error"))
			assert.Assert(t, strings.Contains(runtime, "prepare_statement :: proc"))
			assert.Assert(t, strings.Contains(titles, "queries.read_column("))
			assert.Assert(t, strings.Contains(pages, "queries.read_column("))
			assert.Equal(t, strings.Count(runtime, "read_column :: proc"), 1)
			_, titlesRuntime := contents["titles_queries/query_runtime.odin"]
			_, pagesRuntime := contents["pages_queries/query_runtime.odin"]
			assert.Assert(t, !titlesRuntime && !pagesRuntime)
			_, flatTitles := contents["titles.sql.odin"]
			_, flatPages := contents["pages.sql.odin"]
			assert.Assert(t, !flatTitles && !flatPages)
			return nil
		}, func(cause error) error { return cause }))
}
