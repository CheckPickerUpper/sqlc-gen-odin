package testresults_test

import (
	"strings"
	"testing"
	"time"

	"github.com/samber/mo"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"

	"github.com/CheckPickerUpper/sqlc-gen-odin/internal/testresults"
)

// resultLines joins go test JSON events into the file gotestsum writes.
func resultLines(events ...string) string {
	return strings.Join(events, "\n") + "\n"
}

// packageEvent is one go test JSON event about a package, which is every
// test of the package added up rather than one test.
const packageEvent = `{"Action":"pass","Package":"example/one","Elapsed":9.9}`

// testEvent is one go test JSON event about a test and how long it ran.
func testEvent(action string, name string, elapsed string) string {
	return testEventIn("example/one", action, name, elapsed)
}

// testEventIn is one go test JSON event about a test of a named package.
func testEventIn(importPath string, action string, name string, elapsed string) string {
	return `{"Action":"` + action + `","Package":"` + importPath + `","Test":"` + name + `","Elapsed":` + elapsed + `}`
}

// cachedPackageOutput is the line `go test` prints for a package it answered
// from its cache, as the JSON event that carries it. It arrives after that
// package's own test events, which is why which package was replayed is known
// only once the whole file has been read.
func cachedPackageOutput(importPath string) string {
	return `{"Action":"output","Package":"` + importPath + `","Output":"ok  \tttt\t(cached)\n"}`
}

func TestReadReportsOnlyTheTestsOverTheLimit(t *testing.T) {
	assert.NilError(t, mo.Fold(testresults.Read(strings.NewReader(resultLines(
		packageEvent,
		testEvent("pass", "TestFast", "0.49"),
		testEvent("pass", "TestSlow", "0.6"),
		testEvent("run", "TestSlow", "0"),
	))),
		func(reading testresults.Reading) error {
			assert.Assert(t, cmp.DeepEqual(reading.TooSlow, []testresults.SlowTest{
				{Package: "example/one", Name: "TestSlow", Elapsed: 600 * time.Millisecond},
			}))
			return nil
		},
		func(cause error) error { return cause }))
}

func TestReadCountsTheLimitItselfAsTooSlow(t *testing.T) {
	assert.NilError(t, mo.Fold(testresults.Read(strings.NewReader(resultLines(
		testEvent("pass", "TestAtTheLimit", "0.5"),
	))),
		func(reading testresults.Reading) error {
			assert.Assert(t, cmp.DeepEqual(reading.TooSlow, []testresults.SlowTest{
				{Package: "example/one", Name: "TestAtTheLimit", Elapsed: testresults.Limit},
			}))
			return nil
		},
		func(cause error) error { return cause }))
}

func TestReadReportsTheSlowestFirst(t *testing.T) {
	assert.NilError(t, mo.Fold(testresults.Read(strings.NewReader(resultLines(
		testEvent("pass", "TestMiddle", "1.5"),
		testEvent("fail", "TestSlowest", "3"),
		testEvent("pass", "TestQuickest", "0.75"),
	))),
		func(reading testresults.Reading) error {
			names := []string{}
			for _, slow := range reading.TooSlow {
				names = append(names, slow.Name)
			}
			assert.Assert(t, cmp.DeepEqual(names, []string{"TestSlowest", "TestMiddle", "TestQuickest"}))
			return nil
		},
		func(cause error) error { return cause }))
}

func TestReadRefusesResultsThatHoldNoTest(t *testing.T) {
	// A run that dies before its first test finishes still names each test it
	// started, so a started test is not a test result.
	assert.Assert(t, mo.Fold(testresults.Read(strings.NewReader(resultLines(
		packageEvent,
		testEvent("run", "TestStartedAndNeverFinished", "0"),
	))),
		func(testresults.Reading) bool { return false },
		func(findError error) bool {
			assert.Error(t, findError, "read 2 events, no test result and no cached package; a duration limit over no test answers for nothing")
			return true
		}), "reading succeeded without a test result or cached package")
}

func TestReadRefusesALineItCannotRead(t *testing.T) {
	assert.Assert(t, mo.Fold(testresults.Read(strings.NewReader(resultLines(
		testEvent("pass", "TestFast", "0.01"),
		`{"Action":"pass",`,
	))),
		func(testresults.Reading) bool { return false },
		func(findError error) bool {
			assert.Error(t, findError, `line 2, {"Action":"pass",: unexpected end of JSON input`)
			return true
		}), "reading succeeded with an unreadable line")
}

func TestReadLeavesACachedPackagesTestsUnjudged(t *testing.T) {
	// A cached package replays the elapsed times of the run that recorded
	// them, so judging them refuses a push over a measurement this run never
	// took, and re-running reports the same numbers.
	assert.NilError(t, mo.Fold(testresults.Read(strings.NewReader(resultLines(
		testEvent("pass", "TestSlowWhenItLastRan", "0.97"),
		cachedPackageOutput("example/one"),
		packageEvent,
	))),
		func(reading testresults.Reading) error {
			assert.Assert(t, cmp.DeepEqual(reading.TooSlow, []testresults.SlowTest{}))
			assert.Assert(t, cmp.DeepEqual(reading.CachedPackages, []string{"example/one"}))
			assert.Equal(t, reading.TestsMeasured, 0)
			return nil
		},
		func(cause error) error { return cause }))
}

func TestReadStillJudgesThePackagesARunMeasured(t *testing.T) {
	assert.NilError(t, mo.Fold(testresults.Read(strings.NewReader(resultLines(
		testEventIn("example/cached", "pass", "TestSlowWhenItLastRan", "0.97"),
		cachedPackageOutput("example/cached"),
		testEventIn("example/measured", "pass", "TestSlow", "0.6"),
	))),
		func(reading testresults.Reading) error {
			assert.Assert(t, cmp.DeepEqual(reading.TooSlow, []testresults.SlowTest{
				{Package: "example/measured", Name: "TestSlow", Elapsed: 600 * time.Millisecond},
			}))
			assert.Assert(t, cmp.DeepEqual(reading.CachedPackages, []string{"example/cached"}))
			assert.Equal(t, reading.TestsMeasured, 1)
			return nil
		},
		func(cause error) error { return cause }))
}

func TestReadAcceptsAResultsFileWhoseEveryPackageWasCached(t *testing.T) {
	// Nothing was measured, so there is nothing to judge; refusing here would
	// fail every run go's cache answers.
	assert.NilError(t, mo.Fold(testresults.Read(strings.NewReader(resultLines(
		cachedPackageOutput("example/one"),
		packageEvent,
	))),
		func(reading testresults.Reading) error {
			assert.Assert(t, cmp.DeepEqual(reading.CachedPackages, []string{"example/one"}))
			assert.Equal(t, reading.TestsMeasured, 0)
			return nil
		},
		func(cause error) error { return cause }))
}

func TestJudgeReportsATestOverTheLimitWithItsTimeAndPassesTheRun(t *testing.T) {
	// A test's elapsed time depends on how loaded the machine is, so a test
	// that reaches the limit is reported, and the run it is in still passes.
	assert.NilError(t, mo.Fold(testresults.Judge("bin/test-results.json", strings.NewReader(resultLines(
		testEvent("pass", "TestFast", "0.01"),
		testEvent("pass", "TestSlow", "0.6"),
	))),
		func(report string) error {
			assert.Equal(t, report, "bin/test-results.json: these tests took 500ms or longer; each is reported, and none fails the run:\n  example/one TestSlow ran for 600ms")
			return nil
		},
		func(cause error) error { return cause }))
}
