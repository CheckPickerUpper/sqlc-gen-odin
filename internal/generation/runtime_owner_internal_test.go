package generation

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
	"text/template"

	"github.com/samber/mo"
	"gotest.tools/v3/assert"
)

// importingEngines is every engine whose blocks can name another package's
// runtime, with that runtime's exports and the block runtime pieces a block
// importing it as owner writes.
func importingEngines(t *testing.T) []importingEngine {
	t.Helper()
	engines := []importingEngine{}
	for _, engine := range supportedEngines() {
		switch engine.runtimeImport.(type) {
		case runtimeImportable:
			engines = append(engines, importingEngine{engine: engine, exports: readExports(t, engine), blockPieces: readBlockPieces(t, engine)})
		case ownRuntimeOnly:
		case nil:
		}
	}
	assert.Assert(t, len(engines) > 0, "no supported engine can import another package's runtime")
	return engines
}

// importingEngine is one engine whose blocks can import a runtime: the
// runtime's exports and the block runtime a block importing it writes.
type importingEngine struct {
	engine      databaseEngine
	exports     runtimeExports
	blockPieces []runtimePiece
}

// readExports is the engine's runtime exports, as the owning block reads them.
func readExports(t *testing.T, engine databaseEngine) runtimeExports {
	t.Helper()
	return mo.Fold(parseEngineTemplates(engine, ownRuntime{}, returnRows{}),
		func(templates *template.Template) runtimeExports {
			return mo.Fold(readRuntimeExports(templates, engine),
				func(exports runtimeExports) runtimeExports { return exports },
				func(cause error) runtimeExports {
					t.Fatalf("reading the %s runtime's exports: %v", engine.name, cause)
					return runtimeExports{engine: engine.name, names: []string{}}
				})
		},
		func(cause error) runtimeExports {
			t.Fatalf("parsing the %s templates: %v", engine.name, cause)
			return runtimeExports{engine: engine.name, names: []string{}}
		})
}

// readBlockPieces is every block runtime piece of the engine, rendered for a
// block that imports its runtime as the package owner.
func readBlockPieces(t *testing.T, engine databaseEngine) []runtimePiece {
	t.Helper()
	imported := importedRuntime{runtimeImport: odinImport{alias: "owner", path: "shared:owner"}}
	return mo.Fold(parseEngineTemplates(engine, imported, returnRows{}),
		func(templates *template.Template) []runtimePiece {
			return mo.Fold(folderRuntimePieces(templates, engine, blockRuntimeFolder),
				func(pieces []runtimePiece) []runtimePiece { return pieces },
				func(cause error) []runtimePiece {
					t.Fatalf("rendering the %s block runtime for an imported runtime: %v", engine.name, cause)
					return []runtimePiece{}
				})
		},
		func(cause error) []runtimePiece {
			t.Fatalf("parsing the %s templates for an imported runtime: %v", engine.name, cause)
			return []runtimePiece{}
		})
}

// unqualifiedWordPattern matches a whole word of Odin code that no `.`
// precedes, so neither a package's member nor a field.
var unqualifiedWordPattern = regexp.MustCompile(`(?:^|[^.A-Za-z0-9_])([A-Za-z_][A-Za-z0-9_]*)`)

// TestBlockRuntimeNamesTheOwnersExportsThroughItsImport renders every block
// runtime piece, not only those a golden case uses, for a block that imports
// its runtime, and checks that none names a declaration the owner exports
// unqualified, which would not compile in the importing package.
func TestBlockRuntimeNamesTheOwnersExportsThroughItsImport(t *testing.T) {
	for _, importing := range importingEngines(t) {
		for _, piece := range importing.blockPieces {
			for _, match := range unqualifiedWordPattern.FindAllStringSubmatch(readOdinCode(piece.code).text, -1) {
				assert.Assert(t, !slices.Contains(importing.exports.names, match[1]),
					"%s block runtime piece %s names %s, which the runtime's owner exports, without the owner's package:\n%s", importing.engine.name, piece.name, match[1], piece.code)
			}
		}
	}
}

// TestFromRuntimeRefusesEveryBlockRuntimeDeclaration checks that fromRuntime
// refuses each name a block runtime piece declares, so no template can name
// the owner's private copy of a helper, and that no block piece declares a
// name the owner exports, which every block would then declare twice.
func TestFromRuntimeRefusesEveryBlockRuntimeDeclaration(t *testing.T) {
	for _, importing := range importingEngines(t) {
		fromRuntime := importing.exports.fromRuntime(ownRuntime{})
		for _, piece := range importing.blockPieces {
			for _, declared := range readOdinCode(piece.code).declarations() {
				_, refusal := fromRuntime(declared)
				unexported := RuntimeNameNotExportedError{Engine: "", Name: ""}
				assert.Assert(t, errors.As(refusal, &unexported) && unexported.Name == declared,
					"fromRuntime accepted %s, which %s block runtime piece %s declares: %v", declared, importing.engine.name, piece.name, refusal)
			}
		}
	}
}

// runtimeImportLinePattern matches the line a dependent golden imports the
// owning case's generated package by.
var runtimeImportLinePattern = regexp.MustCompile(`(?m)^import ([A-Za-z_][A-Za-z0-9_]*) "cases:([a-z0-9_]+)/([a-z0-9_]+)/generated"$`)

// TestImportedRuntimeExportsOnlyWhatItsDependentsName reads every golden case
// that imports another case's runtime, and checks that each public
// declaration in the owning case's runtime files is a per-connection
// declaration or outcome type the runtime exports, or a name the dependent
// golden calls through the owner's package. Every other helper is private,
// because each block writes its own copy.
func TestImportedRuntimeExportsOnlyWhatItsDependentsName(t *testing.T) {
	exportsByEngine := map[string]runtimeExports{}
	for _, importing := range importingEngines(t) {
		exportsByEngine[importing.engine.name] = importing.exports
	}
	dependents, globError := filepath.Glob(filepath.Join("..", "..", "testdata", "*", "*", "generated", "*.odin"))
	assert.NilError(t, globError)
	pairs := 0
	for _, dependentFile := range dependents {
		dependentCode := readGoldenFile(t, dependentFile)
		for _, imported := range runtimeImportLinePattern.FindAllStringSubmatch(dependentCode, -1) {
			pairs++
			alias, engineName, ownerCase := imported[1], imported[2], imported[3]
			exports, known := exportsByEngine[engineName]
			assert.Assert(t, known, "%s imports the runtime of a %s case, an engine whose runtime cannot be imported", dependentFile, engineName)
			dependentWords := readOdinCode(dependentCode).text
			ownerRuntimeFiles, ownerGlobError := filepath.Glob(filepath.Join("..", "..", "testdata", engineName, ownerCase, "generated", "query_runtime*.odin"))
			assert.NilError(t, ownerGlobError)
			assert.Assert(t, len(ownerRuntimeFiles) > 0, "%s imports %s/%s, whose golden holds no runtime file", dependentFile, engineName, ownerCase)
			for _, ownerFile := range ownerRuntimeFiles {
				for _, public := range readOdinCode(readGoldenFile(t, ownerFile)).publicDeclarations() {
					named := regexp.MustCompile(`\b` + regexp.QuoteMeta(alias+"."+public) + `\b`).MatchString(dependentWords)
					assert.Assert(t, slices.Contains(exports.names, public) || named,
						"%s declares %s public, which is neither a declaration the %s runtime exports nor one %s names through %s", ownerFile, public, engineName, dependentFile, alias)
				}
			}
		}
	}
	assert.Assert(t, pairs > 0, "no golden case imports another case's runtime")
}

// readGoldenFile is one golden file's contents.
func readGoldenFile(t *testing.T, path string) string {
	t.Helper()
	contents, readError := os.ReadFile(path)
	assert.NilError(t, readError)
	return string(contents)
}
