package main_test

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

// TestReturnRowsWritesWhatTheDefaultWrites generates every SQLite case that
// sets no interrupted_reads with the option set to return_rows, and checks
// each file equals the case's generated/, which the plugin writes without the
// option: return_rows is the default, so naming it changes no byte.
func TestReturnRowsWritesWhatTheDefaultWrites(t *testing.T) {
	run := prepareRecordingPlugin(t)
	for _, goldenCase := range findGoldenCases(t) {
		if !strings.HasPrefix(goldenCase.name, "sqlite/") || goldenCase.expectsError() {
			continue
		}
		request := run.generateRequest(t, goldenCase)
		options := map[string]any{}
		assert.NilError(t, json.Unmarshal(request.GetPluginOptions(), &options))
		if _, chosen := options["interrupted_reads"]; chosen {
			continue
		}
		t.Run(goldenCase.name, func(t *testing.T) {
			// Not parallel, for the reason TestGenerateMatchesGolden gives.
			returningRows := withPluginOptions(t, request, func(options map[string]any) { options["interrupted_reads"] = "return_rows" })
			assert.Assert(t, cmp.DeepEqual(readFolderFiles(t, filepath.Join(goldenCase.folder, "generated")), generatedFiles(t, returningRows)))
		})
	}
}
