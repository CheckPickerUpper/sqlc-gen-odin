// Command test-duration-limit reports each test of a run that took as long as
// or longer than the limit every test in this repository is meant to stay
// under. It reads the go test JSON results file named on the command line, the
// one `make check` writes with gotestsum's --jsonfile, and fails only when it
// cannot read that file.
package main

import (
	"bytes"
	"fmt"
	"os"

	"github.com/samber/mo"

	"github.com/CheckPickerUpper/sqlc-gen-odin/internal/testresults"
)

// main reads the results file named as the one argument and prints its
// report, exiting nonzero only when the results cannot be read.
func main() {
	if len(os.Args) != 2 {
		fmt.Fprintf(os.Stderr, "usage: %s <go test JSON results file>\n", os.Args[0])
		os.Exit(2)
	}
	resultsPath := os.Args[1]
	status := mo.Fold(mo.TupleToResult(os.ReadFile(resultsPath)),
		func(results []byte) int {
			return mo.Fold(testresults.Judge(resultsPath, bytes.NewReader(results)),
				func(report string) int {
					if report != "" {
						fmt.Fprintln(os.Stderr, report)
					}
					return 0
				},
				func(readingError error) int {
					fmt.Fprintln(os.Stderr, readingError)
					return 1
				})
		},
		func(readError error) int {
			fmt.Fprintln(os.Stderr, "reading the test results:", readError)
			return 1
		})
	os.Exit(status)
}
