package generation

import "strings"

// fileBuild is which builds of the generated package compile a generated
// file: every build, or only `odin test`.
//
//sumtype:decl
type fileBuild interface {
	// conditionLine is the line a file of this build starts with, before
	// its package line.
	conditionLine() string
}

// everyBuild is a file every build of the package compiles.
type everyBuild struct{}

// testBuildOnly is a file only `odin test` compiles: its first line is
// `#+test`, so a normal build leaves out what it declares.
type testBuildOnly struct{}

func (everyBuild) conditionLine() string    { return "" }
func (testBuildOnly) conditionLine() string { return "#+test\n" }

// testOnlyQueryFileSuffix ends the name of a query file whose queries only
// tests run, such as fixtures_test.sql.
const testOnlyQueryFileSuffix = "_test.sql"

// sqlFileBuild is the build a query file's generated Odin belongs to: only
// `odin test` for a file named <name>_test.sql, every build otherwise.
func sqlFileBuild(sqlFileName string) fileBuild {
	if strings.HasSuffix(sqlFileName, testOnlyQueryFileSuffix) {
		return testBuildOnly{}
	}
	return everyBuild{}
}
