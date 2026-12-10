package main_test

import (
	"encoding/json"
	"github.com/CheckPickerUpper/outcome"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/samber/mo"
	"github.com/sqlc-dev/plugin-sdk-go/plugin"
	"google.golang.org/protobuf/proto"
	"gotest.tools/v3/assert"

	"github.com/CheckPickerUpper/sqlc-gen-odin/internal/generation"
)

// runtimeImportCase is the golden case whose block names another case's
// generated package with the runtime_import option.
const runtimeImportCase = "sqlite/runtime_import"

// topLevelDeclaration matches a name a generated file declares at the start of a line.
var topLevelDeclaration = regexp.MustCompile(`(?m)^([A-Za-z_][A-Za-z0-9_]*) (?:::|:=)`)

// generatedDeclarations is every top-level name each generated file declares, by file.
func generatedDeclarations(t *testing.T, request *plugin.GenerateRequest) map[string][]string {
	t.Helper()
	declarations := map[string][]string{}
	assert.NilError(t, outcome.Fold(generation.Generate(t.Context(), request),
		func(response *plugin.GenerateResponse) error {
			for _, file := range response.GetFiles() {
				names := []string{}
				for _, match := range topLevelDeclaration.FindAllStringSubmatch(string(file.GetContents()), -1) {
					names = append(names, match[1])
				}
				declarations[file.GetName()] = names
			}
			return nil
		},
		func(cause error) error { return cause }))
	return declarations
}

// withPluginOptions is the request with its plugin options changed by edit.
func withPluginOptions(t *testing.T, request *plugin.GenerateRequest, edit func(options map[string]any)) *plugin.GenerateRequest {
	t.Helper()
	options := map[string]any{}
	assert.NilError(t, json.Unmarshal(request.GetPluginOptions(), &options))
	edit(options)
	encoded, encodeError := json.Marshal(options)
	assert.NilError(t, encodeError)
	edited, isRequest := proto.Clone(request).(*plugin.GenerateRequest)
	assert.Assert(t, isRequest)
	edited.PluginOptions = encoded
	return edited
}

// generatedFiles is every file the plugin writes for the request, by name.
func generatedFiles(t *testing.T, request *plugin.GenerateRequest) map[string]string {
	t.Helper()
	files := map[string]string{}
	assert.NilError(t, outcome.Fold(generation.Generate(t.Context(), request),
		func(response *plugin.GenerateResponse) error {
			for _, file := range response.GetFiles() {
				files[file.GetName()] = string(file.GetContents())
			}
			return nil
		},
		func(cause error) error { return cause }))
	return files
}

// TestRuntimeImportBlockDeclaresOnlyPrivateRuntimeCopies generates the
// runtime_import case's request twice: as sqlc sends it, and with the
// runtime_import option removed, when the block writes its own outcome and
// runtime files. With the option, the block writes no outcome file, and each
// name it shares with those files is declared @(private) in its own runtime
// files: its copies of the helpers its statements call. So every outcome type
// and every per-connection declaration, such as prepare_statement and
// Statement_Runner, is the imported package's, and the block exports nothing
// a floor that refuses public helpers would refuse.
func TestRuntimeImportBlockDeclaresOnlyPrivateRuntimeCopies(t *testing.T) {
	run := prepareRecordingPlugin(t)
	request := run.generateRequest(t, goldenCase{name: runtimeImportCase, folder: filepath.Join("testdata", runtimeImportCase)})
	ownRuntimeRequest := withPluginOptions(t, request, func(options map[string]any) {
		_, named := options["runtime_import"]
		assert.Assert(t, named, "%s sets no runtime_import option", runtimeImportCase)
		delete(options, "runtime_import")
	})

	outcomesFile := "query_outcomes.odin"
	ownRuntimeFiles := []string{"query_runtime.odin", "query_runtime_test.odin"}
	runtimeNames := []string{}
	for name, declared := range generatedDeclarations(t, ownRuntimeRequest) {
		if name == outcomesFile || slices.Contains(ownRuntimeFiles, name) {
			runtimeNames = append(runtimeNames, declared...)
		}
	}
	assert.Assert(t, slices.Contains(runtimeNames, "Query_Error") && slices.Contains(runtimeNames, "prepare_statement") && slices.Contains(runtimeNames, "read_row"),
		"without runtime_import the block declares %v", runtimeNames)
	files := generatedFiles(t, request)
	for name, declared := range generatedDeclarations(t, request) {
		assert.Assert(t, name != outcomesFile, "with runtime_import the block still writes %s", name)
		for _, declaration := range declared {
			if !slices.Contains(runtimeNames, declaration) {
				continue
			}
			assert.Assert(t, slices.Contains(ownRuntimeFiles, name) && declaredPrivate(files[name], declaration),
				"with runtime_import %s declares %s, which the block's own runtime declares, other than as a private copy in its runtime files", name, declaration)
		}
	}
}

// declaredPrivate reports whether a generated file declares a name at the
// top level with the private attribute among the attribute lines above it.
func declaredPrivate(contents string, name string) bool {
	pattern := regexp.MustCompile(`(?m)^@\([^)\n]*\bprivate\b[^)\n]*\)\n(?:@\([^)\n]*\)\n)*` + regexp.QuoteMeta(name) + ` (?:::|:=)`)
	return pattern.MatchString(contents)
}

// TestRuntimeImportBlockMarksNoRowWhenItsRuntimeUsesNoErrorCodes generates
// the runtime_import case, whose block names a runtime without error codes,
// with runtime_uses_error_codes set to false. It writes @(not_an_error) on
// none of the block's row types, so a project without custom error-code
// attributes compiles the
// block without declaring that attribute. The case's golden output, which
// leaves the option out, holds the same for an absent option.
func TestRuntimeImportBlockMarksNoRowWhenItsRuntimeUsesNoErrorCodes(t *testing.T) {
	run := prepareRecordingPlugin(t)
	request := run.generateRequest(t, goldenCase{name: runtimeImportCase, folder: filepath.Join("testdata", runtimeImportCase)})
	unmarked := withPluginOptions(t, request, func(options map[string]any) { options["runtime_uses_error_codes"] = false })
	for name, contents := range generatedFiles(t, unmarked) {
		assert.Assert(t, !strings.Contains(contents, "not_an_error"), "with runtime_uses_error_codes false, %s marks a row:\n%s", name, contents)
	}
}

// TestRowsMarkedForARuntimeWithoutErrorCodesDoNotCompile generates the
// runtime_import case, whose block names a runtime without error codes, with
// runtime_uses_error_codes set to true, and checks it as the Odin check does,
// through the case's consumer and a main that calls it, with the strict flags
// and no custom attribute declared, as a project without custom error-code
// attributes runs them.
// The compiler refuses the @(not_an_error) the option wrote, on the rows and
// on the successes the block's own runtime copies declare, and nothing else,
// so a block that claims codes its runtime does not use cannot land.
func TestRowsMarkedForARuntimeWithoutErrorCodesDoNotCompile(t *testing.T) {
	testdata := odinTestdata(t)
	run := prepareRecordingPlugin(t)
	request := run.generateRequest(t, goldenCase{name: runtimeImportCase, folder: filepath.Join("testdata", runtimeImportCase)})
	marked := withPluginOptions(t, request, func(options map[string]any) { options["runtime_uses_error_codes"] = true })
	scratch, scratchError := os.MkdirTemp(scratchRoot(), "sqlc-gen-odin-marked-")
	assert.NilError(t, scratchError)
	t.Cleanup(func() { assert.NilError(t, os.RemoveAll(scratch)) })
	for _, folder := range []string{"generated", "consumer", "main"} {
		assert.NilError(t, os.Mkdir(filepath.Join(scratch, folder), 0o755))
	}
	for name, contents := range generatedFiles(t, marked) {
		assert.NilError(t, os.WriteFile(filepath.Join(scratch, "generated", name), []byte(contents), 0o644))
	}
	for name, contents := range readFolderFiles(t, filepath.Join("testdata", runtimeImportCase, "consumer")) {
		assert.NilError(t, os.WriteFile(filepath.Join(scratch, "consumer", name), []byte(contents), 0o644))
	}
	program := "package main\n\nimport consumer \"../consumer\"\n\nmain :: proc() {\n\tconsumer.use_queries()\n}\n"
	assert.NilError(t, os.WriteFile(filepath.Join(scratch, "main", "main.odin"), []byte(program), 0o644))
	arguments := append([]string{
		"check", filepath.Join(scratch, "main"),
		"-collection:cases=" + testdata,
		"-collection:bindings=" + filepath.Join(testdata, "bindings"),
		"-vet-packages:main,sqlite_runtime_import,sqlite_runtime_import" + consumerPackageSuffix,
	}, strictOdinFlags()...)
	output, checkError := exec.CommandContext(t.Context(), "odin", arguments...).CombinedOutput()
	refused := mo.Fold(mo.TupleToResult(output, checkError),
		func([]byte) bool { return false },
		func(error) bool { return true })
	assert.Assert(t, refused, "odin %s accepted rows marked @(not_an_error):\n%s", strings.Join(arguments, " "), output)
	refusals := []string{}
	for line := range strings.Lines(string(output)) {
		if strings.Contains(line, "Error:") {
			refusals = append(refusals, line)
		}
	}
	assert.Assert(t, len(refusals) > 0, "odin %s failed without naming a refusal:\n%s", strings.Join(arguments, " "), output)
	for _, refusal := range refusals {
		assert.Assert(t, strings.Contains(refusal, filepath.Join(scratch, "generated")+string(filepath.Separator)) && strings.Contains(refusal, "not_an_error"),
			"odin %s refused something other than the attribute:\n%s", strings.Join(arguments, " "), output)
	}
	t.Logf("odin refused the marked rows:\n%s", strings.Join(refusals, ""))
}
