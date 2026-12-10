// Package testresults reads the go test JSON results `make check` writes and
// reports which tests ran for the limit or longer.
package testresults

import (
	"bufio"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/samber/mo"
)

// Limit is the duration every test in this repository is meant to stay under.
// A test that reaches it is reported with its time and fixed from that report;
// reaching it fails nothing, and there is no slow lane and no raised limit.
const Limit = 500 * time.Millisecond

// cachedPackageMarker ends the line `go test` prints for a package it answered
// from its cache, `ok  \t<import path>\t(cached)`. It is the only place a run
// says a package's results were replayed rather than measured.
const cachedPackageMarker = "\t(cached)\n"

// SlowTest is one test that ran for Limit or longer.
type SlowTest struct {
	// Package is the import path of the package that holds the test.
	Package string
	// Name is the test's name, including its subtest path.
	Name string
	// Elapsed is how long the test ran, as go test recorded it.
	Elapsed time.Duration
}

// String names the test and how long it ran.
func (slow SlowTest) String() string {
	return fmt.Sprintf("%s %s ran for %s", slow.Package, slow.Name, slow.Elapsed)
}

// Reading is what one results file holds: the tests this run measured, which
// of them ran too long, and the packages whose results it replayed from go's
// cache instead of running.
//
// @why: a cached package's events carry the elapsed times of the run that
// first recorded them, on whatever machine was running then. Reporting those
// as this run's timings names a measurement nobody took. They are reported as
// unmeasured and left out, because the run that did measure them reported
// them then.
type Reading struct {
	// TooSlow is every measured test that ran for Limit or longer, slowest first.
	TooSlow []SlowTest
	// CachedPackages is the import path of each package whose results were
	// replayed, in the order the file names them.
	CachedPackages []string
	// TestsMeasured is how many tests this run actually ran.
	TestsMeasured int
}

// testEvent is the part of one go test JSON event this limit reads. An event
// with an empty Test is about a whole package.
type testEvent struct {
	Action  string
	Package string
	Test    string
	Elapsed float64
	Output  string
}

// MissingTestResultsError is a results file holding no test result or cached package.
type MissingTestResultsError struct {
	Events int
}

// Error names how many events were read and why there is nothing to judge.
func (missing MissingTestResultsError) Error() string {
	return fmt.Sprintf("read %d event%s, no test result and no cached package; a duration limit over no test answers for nothing", missing.Events, plural(missing.Events))
}

// Read reads go test JSON events and reports the tests that ran too long,
// slowest first, along with the packages the run replayed from go's cache.
//
// It refuses events it cannot read. It refuses results holding no test and no
// cached package, because a duration limit measured over nothing reports a
// pass that answers for nothing; results whose every package was cached hold
// no measurement to judge and are not a refusal.
func Read(results io.Reader) mo.Result[Reading] {
	measured := []SlowTest{}
	cached := []string{}
	cachedPackages := map[string]bool{}
	testsPerPackage := map[string]int{}
	events, testsSeen := 0, 0
	lines := bufio.NewScanner(results)
	outcome := mo.Ok(Reading{TooSlow: []SlowTest{}, CachedPackages: []string{}, TestsMeasured: 0})
	for lines.Scan() {
		line := strings.TrimSpace(lines.Text())
		if line == "" {
			continue
		}
		events++
		event := testEvent{Action: "", Package: "", Test: "", Elapsed: 0, Output: ""}
		decodeError := json.Unmarshal([]byte(line), &event)
		if !mo.Fold(mo.TupleToResult(event, decodeError),
			func(decoded testEvent) bool {
				if decoded.Test == "" {
					if decoded.Package != "" && strings.HasSuffix(decoded.Output, cachedPackageMarker) && !cachedPackages[decoded.Package] {
						cachedPackages[decoded.Package] = true
						cached = append(cached, decoded.Package)
					}
					return true
				}
				if !endsATest(decoded.Action) {
					return true
				}
				testsSeen++
				testsPerPackage[decoded.Package]++
				elapsed := time.Duration(decoded.Elapsed * float64(time.Second))
				if elapsed >= Limit {
					measured = append(measured, SlowTest{Package: decoded.Package, Name: decoded.Test, Elapsed: elapsed})
				}
				return true
			},
			func(cause error) bool {
				outcome = mo.Err[Reading](fmt.Errorf("line %d, %s: %w", events, line, cause))
				return false
			}) {
			return outcome
		}
	}
	return mo.Fold(mo.EmptyableToOption(lines.Err()),
		func(scanError error) mo.Result[Reading] {
			return mo.Err[Reading](fmt.Errorf("reading the results after %d events: %w", events, scanError))
		},
		func(error) mo.Result[Reading] {
			if testsSeen == 0 && len(cached) == 0 {
				return mo.Err[Reading](MissingTestResultsError{Events: events})
			}
			tooSlow, judged := withoutCachedPackages(measured, testsPerPackage, cachedPackages)
			slices.SortFunc(tooSlow, func(left SlowTest, right SlowTest) int { return cmp.Compare(right.Elapsed, left.Elapsed) })
			return mo.Ok(Reading{TooSlow: tooSlow, CachedPackages: cached, TestsMeasured: judged})
		})
}

// withoutCachedPackages drops the tests of a package this run replayed, and
// counts the tests of the packages it did run.
//
// @why: a package's `(cached)` line arrives after its own tests' events, so
// which package was replayed is known only once the whole file has been read.
func withoutCachedPackages(measured []SlowTest, testsPerPackage map[string]int, cachedPackages map[string]bool) ([]SlowTest, int) {
	judged := 0
	for importPath, count := range testsPerPackage {
		if !cachedPackages[importPath] {
			judged += count
		}
	}
	if len(cachedPackages) == 0 {
		return measured, judged
	}
	kept := []SlowTest{}
	for _, slow := range measured {
		if !cachedPackages[slow.Package] {
			kept = append(kept, slow)
		}
	}
	return kept, judged
}

// endsATest reports whether a go test JSON action ends one test and so
// carries how long it ran. Every other action reports progress or output.
func endsATest(action string) bool {
	switch action {
	case "pass", "fail", "skip":
		return true
	}
	return false
}

// plural is the suffix that makes a count read as English.
func plural(count int) string {
	if count == 1 {
		return ""
	}
	return "s"
}

// Judge reads a results file and is what `make check` makes of it: the
// report to print, naming each package go replayed from its cache and each
// measured test that took Limit or longer, slowest first, with its time; or
// the refusal of a file it cannot read.
//
// @why: a test's elapsed time depends on how loaded the machine is, so a run
// that fails over one passes on a rerun. A test that reaches the limit is
// reported, so it is fixed from the report, and never fails the run.
func Judge(resultsPath string, results io.Reader) mo.Result[string] {
	return mo.Fold(Read(results),
		func(reading Reading) mo.Result[string] {
			lines := []string{}
			for _, importPath := range reading.CachedPackages {
				lines = append(lines, fmt.Sprintf("%s: %s was answered from go's test cache, so this run timed none of its tests; the run that recorded them reported them then", resultsPath, importPath))
			}
			if len(reading.TooSlow) > 0 {
				lines = append(lines, fmt.Sprintf("%s: these tests took %s or longer; each is reported, and none fails the run:", resultsPath, Limit))
			}
			for _, slow := range reading.TooSlow {
				lines = append(lines, "  "+slow.String())
			}
			return mo.Ok(strings.Join(lines, "\n"))
		},
		func(readingError error) mo.Result[string] {
			return mo.Err[string](fmt.Errorf("%s: %w", resultsPath, readingError))
		})
}
