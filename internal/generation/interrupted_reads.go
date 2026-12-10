package generation

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/samber/mo"
)

// interruptedReads is what a block's :one and :many queries do when they fail
// after they began reading their result, as the interrupted_reads option
// chooses.
//
//sumtype:decl
type interruptedReads interface {
	// spelling is the option's value that chooses this behaviour.
	spelling() string
	// failure is the outcome member a read that stops part way is reported
	// as, which the error_codes option gives a code.
	failure() string
	// countsRows says whether the templates write a read that stops part
	// way as a Read_Stopped failure, rather than a Reading_Interrupted
	// member holding the rows read.
	countsRows() bool
}

// returnRows is a block whose queries return what they read before a failure,
// in a Reading_Interrupted member of their outcome: v0.2.0's behaviour.
type returnRows struct{}

// countRows is a block whose queries free what they read before a failure and
// return a Query_Error whose failure is Read_Stopped, counting the rows they
// completed.
type countRows struct{}

func (returnRows) spelling() string { return "return_rows" }
func (returnRows) failure() string  { return "Reading_Interrupted" }
func (returnRows) countsRows() bool { return false }

func (countRows) spelling() string { return "count_rows" }
func (countRows) failure() string  { return "Read_Stopped" }
func (countRows) countsRows() bool { return true }

// everyInterruptedReads lists every behaviour the option can choose, the
// default first.
func everyInterruptedReads() []interruptedReads {
	return []interruptedReads{returnRows{}, countRows{}}
}

// interruptedReadsSetting is the interrupted_reads option as sqlc.yaml spells
// it, read into the behaviour it chooses.
type interruptedReadsSetting struct {
	reads interruptedReads
}

// UnknownInterruptedReadsError is an interrupted_reads value that names no
// behaviour.
type UnknownInterruptedReadsError struct {
	Value    string
	Accepted []string
}

// Error names the value and the values the option accepts.
func (unknown UnknownInterruptedReadsError) Error() string {
	quoted := []string{}
	for _, accepted := range unknown.Accepted {
		quoted = append(quoted, fmt.Sprintf("%q", accepted))
	}
	return fmt.Sprintf("plugin option \"interrupted_reads\" is %q; it takes %s", unknown.Value, strings.Join(quoted, " or "))
}

// UnmarshalJSON reads the option's value, refusing one that names no
// behaviour.
func (setting *interruptedReadsSetting) UnmarshalJSON(encoded []byte) error {
	spelled := ""
	return mo.Fold(mo.EmptyableToOption(json.Unmarshal(encoded, &spelled)),
		func(decodeError error) error { return decodeError },
		func(error) error {
			accepted := []string{}
			for _, reads := range everyInterruptedReads() {
				if reads.spelling() == spelled {
					*setting = interruptedReadsSetting{reads: reads}
					return nil
				}
				accepted = append(accepted, reads.spelling())
			}
			return UnknownInterruptedReadsError{Value: spelled, Accepted: accepted}
		})
}

// interruptedReadsSupport is whether an engine's block can choose what its
// queries do when a read stops part way.
//
//sumtype:decl
type interruptedReadsSupport interface {
	// chosen is the behaviour a block of the engine has: the one its option
	// names, or the default when it names none.
	chosen(engine string, setting mo.Option[interruptedReadsSetting]) mo.Result[interruptedReads]
	// failures is the engine's failures with the one the behaviour reports
	// a read that stops part way as, listed after Query_Error.
	failures(engineFailures []string, reads interruptedReads) []string
}

// interruptedReadsChosen is an engine, SQLite, whose queries report a read
// that stops part way as the interrupted_reads option chooses.
type interruptedReadsChosen struct{}

// interruptedReadsFixed is an engine, PostgreSQL, whose queries report a read
// that stops part way as a Query_Error and leave what they copied to the
// caller's arena, so the option has nothing to choose.
type interruptedReadsFixed struct{}

func (interruptedReadsChosen) chosen(_ string, setting mo.Option[interruptedReadsSetting]) mo.Result[interruptedReads] {
	return mo.Ok(mo.Fold(setting,
		func(given interruptedReadsSetting) interruptedReads { return given.reads },
		func(error) interruptedReads { return returnRows{} }))
}

func (interruptedReadsChosen) failures(engineFailures []string, reads interruptedReads) []string {
	return slices.Insert(slices.Clone(engineFailures), 1, reads.failure())
}

func (interruptedReadsFixed) chosen(engine string, setting mo.Option[interruptedReadsSetting]) mo.Result[interruptedReads] {
	return mo.Fold(setting,
		func(given interruptedReadsSetting) mo.Result[interruptedReads] {
			return mo.Err[interruptedReads](UnsupportedInterruptedReadsError{Engine: engine, Value: given.reads.spelling()})
		},
		func(error) mo.Result[interruptedReads] { return mo.Ok[interruptedReads](returnRows{}) })
}

func (interruptedReadsFixed) failures(engineFailures []string, _ interruptedReads) []string {
	return engineFailures
}

// UnsupportedInterruptedReadsError is the interrupted_reads option on an
// engine whose queries have one way to report a read that stops part way.
type UnsupportedInterruptedReadsError struct {
	Engine string
	Value  string
}

// Error names the option, its value and the engine.
func (unsupported UnsupportedInterruptedReadsError) Error() string {
	return fmt.Sprintf("plugin option \"interrupted_reads\" is %q, but it is supported only for sqlite, not %s", unsupported.Value, unsupported.Engine)
}
