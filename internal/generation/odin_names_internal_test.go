package generation

import (
	"slices"
	"testing"
	"text/template"

	"github.com/samber/mo"
	"gotest.tools/v3/assert"

	"github.com/CheckPickerUpper/sqlc-gen-odin/internal/typemapping"
)

// TestNameCases checks how sqlc and SQL names become Odin procedure, type
// and constant names.
func TestNameCases(t *testing.T) {
	cases := []struct {
		name      string
		snake     string
		ada       string
		screaming string
	}{
		{name: "GetAuthorByID", snake: "get_author_by_id", ada: "Get_Author_By_Id", screaming: "GET_AUTHOR_BY_ID"},
		{name: "HTTPServerLog", snake: "http_server_log", ada: "Http_Server_Log", screaming: "HTTP_SERVER_LOG"},
		{name: "md5_hash", snake: "md5_hash", ada: "Md5_Hash", screaming: "MD5_HASH"},
		{name: "in-review", snake: "in_review", ada: "In_Review", screaming: "IN_REVIEW"},
		{name: "List2Authors", snake: "list2_authors", ada: "List2_Authors", screaming: "LIST2_AUTHORS"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, snakeCase(testCase.name), testCase.snake)
			assert.Equal(t, adaCase(testCase.name), testCase.ada)
			assert.Equal(t, screamingCase(testCase.name), testCase.screaming)
		})
	}
}

// TestEveryTypeTableHelperIsARuntimePiece checks that each helper the type
// table names is declared by a runtime piece of the row's engine, so a new
// row cannot name a helper nobody wrote.
func TestEveryTypeTableHelperIsARuntimePiece(t *testing.T) {
	assert.NilError(t, mo.Fold(typemapping.Load(),
		func(table typemapping.Table) error {
			declaredByEngine := map[string][]string{}
			for _, engine := range supportedEngines() {
				assert.NilError(t, mo.Fold(parseEngineTemplates(engine, ownRuntime{}, returnRows{}),
					func(templates *template.Template) error {
						return mo.Fold(runtimePieces(templates, engine, ownRuntime{}, blockTypes{enums: sqlEnums{defaultSchema: "", ordered: []odinEnum{}, index: map[sqlEnumKey]odinEnum{}}, distinct: distinctTypeSet{ordered: []distinctColumnType{}}, queryName: plainQueryName{}}),
							func(pieces []runtimePiece) error {
								for _, piece := range pieces {
									declaredByEngine[engine.name] = append(declaredByEngine[engine.name], readOdinCode(piece.code).declarations()...)
								}
								return nil
							},
							func(cause error) error { return cause })
					},
					func(cause error) error { return cause }))
			}
			for _, mapping := range table.Mappings() {
				declared, engineKnown := declaredByEngine[mapping.Engine]
				assert.Assert(t, engineKnown, "row %s %q names engine %s, which is not supported", mapping.Engine, mapping.SQLType, mapping.Engine)
				for _, helper := range []string{mapping.ReadHelper, mapping.WriteHelper} {
					assert.Assert(t, slices.Contains(declared, helper), "row %s %q names helper %s, which no file in the runtime folders of templates/%s declares", mapping.Engine, mapping.SQLType, helper, mapping.Engine)
				}
			}
			return nil
		},
		func(cause error) error { return cause }))
}
