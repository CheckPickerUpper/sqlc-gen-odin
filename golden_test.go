package main_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/CheckPickerUpper/outcome"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/samber/mo"
	"github.com/sqlc-dev/plugin-sdk-go/codegen"
	"github.com/sqlc-dev/plugin-sdk-go/plugin"
	"google.golang.org/protobuf/proto"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
	"gotest.tools/v3/golden"

	"github.com/CheckPickerUpper/sqlc-gen-odin/internal/generation"
)

// strictOdinFlags are the strictest checks the generated code must pass, as
// a project that declares no custom attribute runs them.
// -vet-unused-procedures needs -vet-packages, which the test names.
func strictOdinFlags() []string {
	return []string{
		"-vet",
		"-strict-style",
		"-vet-cast",
		"-vet-using-param",
		"-vet-unused-procedures",
		"-disallow-do",
		"-warnings-as-errors",
	}
}

// odinCheckFlags are the strict flags with the custom attributes the
// error_codes and runtime_uses_error_codes options write declared.
func odinCheckFlags() []string {
	return append(strictOdinFlags(), "-custom-attribute:error_code,not_an_error")
}

// pluginName is the command sqlc.yaml runs as the process plugin.
const pluginName = "sqlc-gen-odin"

// recordedRequestFile is the file the recording plugin writes sqlc's
// generate request to, in the folder sqlc runs in.
const recordedRequestFile = "generate_request.pb"

// sqlcRun is what every case shares about the sqlc on PATH: its version,
// which keys the request cache, and the folder holding the recording plugin.
type sqlcRun struct {
	version      string
	pluginFolder string
	requestCache string
}

// TestMain records sqlc's generate request when sqlc starts this test binary
// through the sqlc-gen-odin link. Otherwise it runs the tests.
func TestMain(main *testing.M) {
	if filepath.Base(os.Args[0]) == pluginName {
		// The recording program answers the SDK's fixed Handler signature.
		codegen.Run(func(ctx context.Context, request *plugin.GenerateRequest) (*plugin.GenerateResponse, error) {
			response := (*plugin.GenerateResponse)(nil)
			recordError := mo.Fold(recordRequest(ctx, request),
				func(recorded *plugin.GenerateResponse) error {
					response = recorded
					return nil
				},
				func(cause error) error { return cause })
			return response, recordError
		})
		return
	}
	os.Exit(main.Run())
}

// recordRequest is the plugin sqlc runs on a cache miss: it writes the
// request sqlc sent to recordedRequestFile and answers with no files.
func recordRequest(_ context.Context, request *plugin.GenerateRequest) mo.Result[*plugin.GenerateResponse] {
	return mo.Fold(mo.TupleToResult(proto.Marshal(request)),
		func(encoded []byte) mo.Result[*plugin.GenerateResponse] {
			return mo.Fold(mo.EmptyableToOption(os.WriteFile(recordedRequestFile, encoded, 0o644)),
				func(writeError error) mo.Result[*plugin.GenerateResponse] {
					return mo.Err[*plugin.GenerateResponse](fmt.Errorf("recording the request: %w", writeError))
				},
				func(error) mo.Result[*plugin.GenerateResponse] {
					return mo.Ok(&plugin.GenerateResponse{Files: []*plugin.File{}})
				})
		},
		func(encodeError error) mo.Result[*plugin.GenerateResponse] {
			return mo.Err[*plugin.GenerateResponse](fmt.Errorf("encoding the request: %w", encodeError))
		})
}

// prepareRecordingPlugin links this binary as sqlc-gen-odin in a scratch
// folder and reads sqlc's version once for all the golden cases.
func prepareRecordingPlugin(t *testing.T) sqlcRun {
	t.Helper()
	folder, folderError := os.MkdirTemp(scratchRoot(), "sqlc-gen-odin-plugin-")
	assert.NilError(t, folderError, "making the plugin folder")
	t.Cleanup(func() { assert.NilError(t, os.RemoveAll(folder)) })
	testBinary, binaryError := os.Executable()
	assert.NilError(t, binaryError, "finding the test binary")
	assert.NilError(t, os.Symlink(testBinary, filepath.Join(folder, pluginName)), "linking the plugin")
	version, versionError := exec.CommandContext(t.Context(), "sqlc", "version").Output()
	assert.NilError(t, versionError, "reading sqlc's version")
	userCache, cacheError := os.UserCacheDir()
	assert.NilError(t, cacheError, "finding the user cache folder")
	requestCache := filepath.Join(userCache, "sqlc-gen-odin", "sqlc-requests")
	assert.NilError(t, os.MkdirAll(requestCache, 0o755), "making the request cache")
	return sqlcRun{version: strings.TrimSpace(string(version)), pluginFolder: folder, requestCache: requestCache}
}

// scratchRoot is the folder test scratch goes in: $TEST_SCRATCH when set,
// otherwise the system's temporary folder.
func scratchRoot() string {
	if root := os.Getenv("TEST_SCRATCH"); root != "" {
		return root
	}
	return os.TempDir()
}

// goldenCase is one folder under testdata/<engine>/<shape> holding sqlc.yaml,
// schema.sql, query.sql and either generated/ with consumer/, or expected_error.txt.
type goldenCase struct {
	name   string
	folder string
}

// expectedErrorFile is the file a case holds when generation must fail.
const expectedErrorFile = "expected_error.txt"

// sqlcInputs are the files of a case sqlc reads: sqlc.yaml, schema.sql and
// query.sql, then any other query file the case's sqlc.yaml names, such as a
// test-only fixtures_test.sql, in name order. They and sqlc's version key the
// case's cached request.
func (goldenCase goldenCase) sqlcInputs(t *testing.T) []string {
	t.Helper()
	inputs := []string{"sqlc.yaml", "schema.sql", "query.sql"}
	queryFiles, globError := filepath.Glob(filepath.Join(goldenCase.folder, "*.sql"))
	assert.NilError(t, globError)
	for _, queryFile := range queryFiles {
		if name := filepath.Base(queryFile); !slices.Contains(inputs, name) {
			inputs = append(inputs, name)
		}
	}
	return inputs
}

// findGoldenCases lists every case folder under testdata.
func findGoldenCases(t *testing.T) []goldenCase {
	t.Helper()
	configs, globError := filepath.Glob(filepath.Join("testdata", "*", "*", "sqlc.yaml"))
	assert.NilError(t, globError)
	assert.Assert(t, len(configs) > 0, "no case folders under testdata/<engine>/<shape>")
	cases := []goldenCase{}
	for _, config := range configs {
		folder := filepath.Dir(config)
		name, _ := filepath.Rel("testdata", folder)
		cases = append(cases, goldenCase{name: filepath.ToSlash(name), folder: folder})
	}
	return cases
}

// expectsError reports whether the case's generation must fail.
func (goldenCase goldenCase) expectsError() bool {
	return mo.Fold(mo.TupleToResult(os.Stat(filepath.Join(goldenCase.folder, expectedErrorFile))),
		func(fs.FileInfo) bool { return true },
		func(error) bool { return false })
}

// generateRequest is the request sqlc sends the plugin for the case. It is
// read from the cache when sqlc's version and the case's inputs are unchanged;
// otherwise sqlc runs once, in a scratch copy of the inputs, with the
// recording plugin, and the request it sent is cached.
func (run sqlcRun) generateRequest(t *testing.T, goldenCase goldenCase) *plugin.GenerateRequest {
	t.Helper()
	inputs := map[string][]byte{}
	key := sha256.New()
	_, versionWriteError := fmt.Fprintf(key, "sqlc %s\n", run.version)
	assert.NilError(t, versionWriteError)
	for _, input := range goldenCase.sqlcInputs(t) {
		contents, readError := os.ReadFile(filepath.Join(goldenCase.folder, input))
		assert.NilError(t, readError)
		inputs[input] = contents
		_, nameWriteError := fmt.Fprintf(key, "%s %d\n", input, len(contents))
		assert.NilError(t, nameWriteError)
		_, contentsWriteError := key.Write(contents)
		assert.NilError(t, contentsWriteError)
	}
	cached := filepath.Join(run.requestCache, hex.EncodeToString(key.Sum(nil))+".pb")
	encoded := mo.Fold(mo.TupleToResult(os.ReadFile(cached)),
		func(cachedContents []byte) []byte { return cachedContents },
		func(cacheError error) []byte {
			assert.Assert(t, errors.Is(cacheError, fs.ErrNotExist), "reading the request cache: %v", cacheError)
			recorded := run.recordRequest(t, inputs)
			temporary, temporaryError := os.CreateTemp(run.requestCache, "request-*.pb")
			assert.NilError(t, temporaryError)
			_, writeError := temporary.Write(recorded)
			assert.NilError(t, errors.Join(writeError, temporary.Close()))
			assert.NilError(t, os.Rename(temporary.Name(), cached))
			return recorded
		})
	request := &plugin.GenerateRequest{Settings: nil, Catalog: nil, Queries: []*plugin.Query{}, SqlcVersion: "", PluginOptions: []byte{}, GlobalOptions: []byte{}}
	assert.NilError(t, proto.Unmarshal(encoded, request))
	return request
}

// recordRequest runs sqlc generate on the inputs in a scratch folder with
// the recording plugin first on PATH, and returns the request it recorded.
func (run sqlcRun) recordRequest(t *testing.T, inputs map[string][]byte) []byte {
	t.Helper()
	workFolder, folderError := os.MkdirTemp(scratchRoot(), "sqlc-gen-odin-case-")
	assert.NilError(t, folderError)
	t.Cleanup(func() { assert.NilError(t, os.RemoveAll(workFolder)) })
	for name, contents := range inputs {
		assert.NilError(t, os.WriteFile(filepath.Join(workFolder, name), contents, 0o644))
	}
	generate := exec.CommandContext(t.Context(), "sqlc", "generate")
	generate.Dir = workFolder
	generate.Env = append(os.Environ(), "PATH="+run.pluginFolder+string(os.PathListSeparator)+os.Getenv("PATH"))
	output, runError := generate.CombinedOutput()
	assert.NilError(t, runError, "sqlc generate: %s", output)
	encoded, readError := os.ReadFile(filepath.Join(workFolder, recordedRequestFile))
	assert.NilError(t, readError, "sqlc generate did not run the plugin: %s", output)
	return encoded
}

// TestGenerateMatchesGolden generates each case from the request sqlc sends
// for it and compares every generated file, or the generation error, with
// the case's expected output. Run with -update to rewrite the expected output.
func TestGenerateMatchesGolden(t *testing.T) {
	run := prepareRecordingPlugin(t)
	for _, goldenCase := range findGoldenCases(t) {
		t.Run(goldenCase.name, func(t *testing.T) {
			// Not parallel: `go test` reports a test's elapsed time as wall
			// clock since it last resumed, so overlapping cases each report
			// the whole group's duration and the duration limit reads one
			// shared second as a second apiece. Each case generates in
			// process from a cached request, so running them one at a time
			// costs milliseconds.
			generated := generation.Generate(t.Context(), run.generateRequest(t, goldenCase))
			if goldenCase.expectsError() {
				assert.Assert(t, outcome.Fold(generated,
					func(*plugin.GenerateResponse) bool { return false },
					func(generateError error) bool {
						golden.Assert(t, generateError.Error()+"\n", filepath.Join(goldenCase.name, expectedErrorFile))
						return true
					}), "generation succeeded, but the case expects %s", expectedErrorFile)
				return
			}
			assert.NilError(t, outcome.Fold(generated,
				func(response *plugin.GenerateResponse) error {
					generated := map[string]string{}
					for _, file := range response.GetFiles() {
						generated[file.GetName()] = string(file.GetContents())
					}
					expectedFolder := filepath.Join(goldenCase.folder, "generated")
					if golden.FlagUpdate() {
						assert.NilError(t, os.RemoveAll(expectedFolder))
						assert.NilError(t, os.MkdirAll(expectedFolder, 0o755))
						for name, contents := range generated {
							assert.NilError(t, os.WriteFile(filepath.Join(expectedFolder, name), []byte(contents), 0o644))
						}
					}
					assert.Assert(t, cmp.DeepEqual(readFolderFiles(t, expectedFolder), generated))
					return nil
				},
				func(cause error) error { return cause }))
		})
	}
}

// readFolderFiles reads every file of a folder, by name.
func readFolderFiles(t *testing.T, folder string) map[string]string {
	t.Helper()
	files := map[string]string{}
	entries, readError := os.ReadDir(folder)
	if errors.Is(readError, fs.ErrNotExist) {
		return files
	}
	assert.NilError(t, readError)
	for _, entry := range entries {
		contents, fileError := os.ReadFile(filepath.Join(folder, entry.Name()))
		assert.NilError(t, fileError)
		files[entry.Name()] = string(contents)
	}
	return files
}

// packageLinePattern finds the package a generated file declares.
var packageLinePattern = regexp.MustCompile(`(?m)^package ([A-Za-z_][A-Za-z0-9_]*)$`)

// consumerPackageSuffix ends the package name of every case's consumer.
const consumerPackageSuffix = "_consumer"

// odinTestdata is the absolute testdata folder an `odin` command reads, once
// this test process has opened every file under it. Go keys a test's cached
// result on the files the test process opens, and the `odin` process the
// test starts opens files Go never sees, so without this an edited consumer,
// runtime program or binding replays the pass of the run before it.
func odinTestdata(t *testing.T) string {
	t.Helper()
	testdata, testdataError := filepath.Abs("testdata")
	assert.NilError(t, testdataError)
	assert.NilError(t, filepath.WalkDir(testdata, func(path string, entry fs.DirEntry, walkError error) error {
		return mo.Fold(mo.EmptyableToOption(walkError),
			func(cause error) error { return cause },
			func(error) error {
				if entry.IsDir() {
					return nil
				}
				_, readError := os.ReadFile(path)
				return readError
			})
	}))
	return testdata
}

// TestExpectedOdinPassesOdinCheck runs one `odin check` with the strict
// flags over every case's consumer, a package whose use_queries calls each
// generated procedure and reads its result, against the pinned bindings.
// Each case's generated package and consumer have their own names, so one
// program imports them all, and every one of them is vetted.
func TestExpectedOdinPassesOdinCheck(t *testing.T) {
	testdata := odinTestdata(t)
	packages := []string{"main"}
	imports := []string{}
	calls := []string{}
	for _, goldenCase := range findGoldenCases(t) {
		if goldenCase.expectsError() {
			continue
		}
		generatedPackage := ""
		for name, contents := range readFolderFiles(t, filepath.Join(goldenCase.folder, "generated")) {
			assert.Assert(t, mo.Fold(mo.EmptyableToOption(packageLinePattern.FindStringSubmatch(contents)),
				func(match []string) bool {
					assert.Assert(t, generatedPackage == "" || generatedPackage == match[1], "%s/generated declares packages %s and %s", goldenCase.name, generatedPackage, match[1])
					generatedPackage = match[1]
					return true
				},
				func(error) bool { return false }), "%s/generated/%s has no package line", goldenCase.name, name)
		}
		consumerPackage := generatedPackage + consumerPackageSuffix
		assert.Assert(t, !slices.Contains(packages, generatedPackage), "%s reuses package %s; give each case its own package option", goldenCase.name, generatedPackage)
		packages = append(packages, generatedPackage, consumerPackage)
		imports = append(imports, fmt.Sprintf("import %s \"cases:%s/consumer\"", consumerPackage, goldenCase.name))
		calls = append(calls, fmt.Sprintf("\t%s.use_queries()", consumerPackage))
	}
	program := fmt.Sprintf("package main\n\n%s\n\nmain :: proc() {\n%s\n}\n", strings.Join(imports, "\n"), strings.Join(calls, "\n"))
	scratch, scratchError := os.MkdirTemp(scratchRoot(), "sqlc-gen-odin-check-")
	assert.NilError(t, scratchError)
	t.Cleanup(func() { assert.NilError(t, os.RemoveAll(scratch)) })
	programFolder := filepath.Join(scratch, "main")
	assert.NilError(t, os.Mkdir(programFolder, 0o755))
	assert.NilError(t, os.WriteFile(filepath.Join(programFolder, "main.odin"), []byte(program), 0o644))
	arguments := append([]string{
		"check", programFolder,
		"-collection:cases=" + testdata,
		"-collection:bindings=" + filepath.Join(testdata, "bindings"),
		"-vet-packages:" + strings.Join(packages, ","),
	}, odinCheckFlags()...)
	output, checkError := exec.CommandContext(t.Context(), "odin", arguments...).CombinedOutput()
	assert.NilError(t, checkError, "odin %s\n%s", strings.Join(arguments, " "), output)
}
