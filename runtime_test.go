package main_test

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CheckPickerUpper/outcome"
	"gotest.tools/v3/assert"
)

// runtimeProgramFolder is the folder of a case that holds the claims run
// against the case's generated package, beside its consumer.
const runtimeProgramFolder = "runtime"

// runtimeProgramPackageSuffix ends the package name of a case's claims:
// `<engine>_<shape>_runtime`.
const runtimeProgramPackageSuffix = "_runtime"

// sharedClaimsPackage is testdata/sqlite/claims, which every case's claims
// import for the tracked database they run on and the judge of each claim.
const sharedClaimsPackage = "sqlite_claims"

// TestGeneratedQueriesRunAsTheirCasesClaim builds and runs, with the strict
// flags, one program over every case's runtime/ package: each package's
// broken_claims calls the case's generated queries on a scratch in-memory
// SQLite database linked from the machine's libsqlite3, prints each claim
// that did not hold, when a query's outcome or what it leaves allocated is
// not what the claim names, and returns how many did not. The program exits
// with their sum. The generated package each one imports is the one
// TestGenerateMatchesGolden compares with the plugin's output for the case's
// cached sqlc request. It is one program, as TestExpectedOdinPassesOdinCheck
// is one check, because each `odin run` rebuilds Odin's core packages the
// claims share; and a program rather than `odin test`, because
// core:testing's runner costs the build about 250ms more than this whole
// program does.
func TestGeneratedQueriesRunAsTheirCasesClaim(t *testing.T) {
	testdata := odinTestdata(t)
	packages := []string{"main", sharedClaimsPackage}
	imports := []string{}
	calls := []string{}
	for _, goldenCase := range findGoldenCases(t) {
		if !outcome.Fold(outcome.TupleToResult(os.Stat(filepath.Join(goldenCase.folder, runtimeProgramFolder))),
			func(fs.FileInfo) bool { return true },
			func(error) bool { return false }) {
			continue
		}
		claimsPackage := strings.ReplaceAll(goldenCase.name, "/", "_") + runtimeProgramPackageSuffix
		packages = append(packages, claimsPackage)
		imports = append(imports, fmt.Sprintf("import %s \"cases:%s/%s\"", claimsPackage, goldenCase.name, runtimeProgramFolder))
		calls = append(calls, fmt.Sprintf("\tbroken += %s.broken_claims()", claimsPackage))
	}
	assert.Assert(t, len(calls) > 0, "no case under testdata holds a %s/ folder", runtimeProgramFolder)
	// SQLite takes the allocation-counter setting only before its first use,
	// so main turns the counters off before any claim opens a database.
	program := fmt.Sprintf("package main\n\nimport \"core:fmt\"\nimport \"core:os\"\nimport sqlite3 \"bindings:sqlite3\"\n%s\n\n"+
		"main :: proc() {\n"+
		"\tif counters := sqlite3.turn_off_the_allocation_counters(); counters != .Ok {\n"+
		"\t\tfmt.eprintln(\"turning off SQLite's allocation counters failed:\", counters)\n"+
		"\t\tos.exit(1)\n"+
		"\t}\n"+
		"\tbroken := 0\n%s\n\tos.exit(broken)\n}\n", strings.Join(imports, "\n"), strings.Join(calls, "\n"))
	scratch, scratchError := os.MkdirTemp(scratchRoot(), "sqlc-gen-odin-runtime-")
	assert.NilError(t, scratchError)
	t.Cleanup(func() { assert.NilError(t, os.RemoveAll(scratch)) })
	programFolder := filepath.Join(scratch, "main")
	assert.NilError(t, os.Mkdir(programFolder, 0o755))
	assert.NilError(t, os.WriteFile(filepath.Join(programFolder, "main.odin"), []byte(program), 0o644))
	arguments := append([]string{
		"run", programFolder,
		"-collection:cases=" + testdata,
		"-collection:bindings=" + filepath.Join(testdata, "bindings"),
		"-out:" + filepath.Join(scratch, "program"),
		// The optimizer would double the build and changes nothing a claim reads.
		"-o:none",
		"-vet-packages:" + strings.Join(packages, ","),
	}, odinCheckFlags()...)
	output, runError := exec.CommandContext(t.Context(), "odin", arguments...).CombinedOutput()
	assert.NilError(t, runError, "odin %s\n%s", strings.Join(arguments, " "), output)
}
