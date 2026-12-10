package generation

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/samber/mo"
)

// memberMarking is what is written above one outcome member's declaration.
//
//sumtype:decl
type memberMarking interface {
	// lines is the marking's lines, each ending in a line feed, written
	// between the member's comment and its declaration.
	lines() string
}

// failureMarking is a failure's code and its message, which a project gives
// together, so a failure is never written with one and not the other.
type failureMarking struct {
	code    string
	message failureMessage
}

// nonFailureMarking is a member that is no failure: a success, or a member
// of a union a failure holds.
type nonFailureMarking struct{}

// lines ends the failure's comment with its message and writes its code.
func (marking failureMarking) lines() string {
	return "// @message " + marking.message.text + "\n" + fmt.Sprintf("@(error_code = %q)", marking.code) + "\n"
}

func (nonFailureMarking) lines() string { return "@(not_an_error)\n" }

// failureMessage is a failure's message as error_messages gives it, read so
// that it fits on the one comment line it is written on.
type failureMessage struct {
	text string
}

// ErrorMessageLineBreakError is an error_messages entry whose message holds
// a line break, which would end the comment it is written in and leave the
// rest of the message in the file as code.
type ErrorMessageLineBreakError struct {
	Failure string
	Message string
}

// Error names the option, the failure and its message.
func (lineBreak ErrorMessageLineBreakError) Error() string {
	return fmt.Sprintf("plugin option \"error_messages\" gives %s the message %q, which holds a line break; write each message on one line", lineBreak.Failure, lineBreak.Message)
}

// readFailureMessage reads one error_messages entry, refusing a message that
// holds a line break.
func readFailureMessage(failure string, message string) mo.Result[failureMessage] {
	if strings.ContainsAny(message, "\r\n") {
		return mo.Err[failureMessage](ErrorMessageLineBreakError{Failure: failure, Message: message})
	}
	return mo.Ok(failureMessage{text: message})
}

// outcomeMarkings is the marking written above each outcome member's
// declaration, keyed by the member's name. It is empty when the project gives
// no error codes and no messages, and then nothing is marked.
type outcomeMarkings struct {
	members map[string]memberMarking
}

// FailureOptionCoverage is how the names one failure option, error_codes or
// error_messages, gives fall against the failures the engine's outcomes hold.
type FailureOptionCoverage struct {
	Option string
	// Missing is each failure the option gives nothing, in the engine's order.
	Missing []string
	// Unknown is each name the option gives that is no failure, sorted.
	Unknown []string
}

// readFailureOptionCoverage compares the names an option gives with the
// failures the engine's outcomes hold.
func readFailureOptionCoverage(option string, failures []string, given map[string]string) FailureOptionCoverage {
	coverage := FailureOptionCoverage{Option: option, Missing: []string{}, Unknown: []string{}}
	for _, failure := range failures {
		if _, isGiven := given[failure]; !isGiven {
			coverage.Missing = append(coverage.Missing, failure)
		}
	}
	for name := range given {
		if !slices.Contains(failures, name) {
			coverage.Unknown = append(coverage.Unknown, name)
		}
	}
	slices.Sort(coverage.Unknown)
	return coverage
}

// covers says whether the option gives each failure and names nothing else.
func (coverage FailureOptionCoverage) covers() bool {
	return len(coverage.Missing) == 0 && len(coverage.Unknown) == 0
}

// gaps names what the option leaves out and what it names that no outcome
// holds, calling what it gives each failure a noun, such as "code".
func (coverage FailureOptionCoverage) gaps(noun string, engine string) []string {
	parts := []string{}
	if len(coverage.Missing) > 0 {
		parts = append(parts, fmt.Sprintf("%q gives no %s to %s", coverage.Option, noun, strings.Join(coverage.Missing, ", ")))
	}
	if len(coverage.Unknown) > 0 {
		parts = append(parts, fmt.Sprintf("%q names %s, which no %s outcome holds", coverage.Option, strings.Join(coverage.Unknown, ", "), engine))
	}
	return parts
}

// FailureOptionsMismatchError is a block whose error_codes and error_messages
// do not each give exactly one entry to every failure the engine's outcomes
// hold. A block that sets either sets both.
type FailureOptionsMismatchError struct {
	Engine   string
	Codes    FailureOptionCoverage
	Messages FailureOptionCoverage
}

// Error names both options, each failure one leaves out and each name that is
// no failure.
func (mismatch FailureOptionsMismatchError) Error() string {
	parts := append(mismatch.Codes.gaps("code", mismatch.Engine), mismatch.Messages.gaps("message", mismatch.Engine)...)
	return fmt.Sprintf("plugin options: %s; give each %s failure exactly one code in \"error_codes\" and one message in \"error_messages\"", strings.Join(parts, "; "), mismatch.Engine)
}

// readOutcomeMarkings pairs each failure with its code and its message, and
// marks each member that is no failure with @(not_an_error), or refuses
// codes and messages that do not each cover the engine's failures.
func readOutcomeMarkings(engine databaseEngine, reads interruptedReads, errorCodes map[string]string, errorMessages map[string]string, queryFiles []odinQueryFile) mo.Result[outcomeMarkings] {
	if len(errorCodes) == 0 && len(errorMessages) == 0 {
		return mo.Ok(outcomeMarkings{members: map[string]memberMarking{}})
	}
	failures := engine.interruptedReads.failures(engine.failures, reads)
	mismatch := FailureOptionsMismatchError{
		Engine:   engine.name,
		Codes:    readFailureOptionCoverage("error_codes", failures, errorCodes),
		Messages: readFailureOptionCoverage("error_messages", failures, errorMessages),
	}
	if !mismatch.Codes.covers() || !mismatch.Messages.covers() {
		return mo.Err[outcomeMarkings](mismatch)
	}
	return mo.Fold(readFailureMarkings(failures, errorCodes, errorMessages),
		func(members map[string]memberMarking) mo.Result[outcomeMarkings] {
			markings := outcomeMarkings{members: members}
			markFixedNonFailures(markings, engine)
			markRows(markings, queryFiles)
			return mo.Ok(markings)
		}, mo.Err[outcomeMarkings])
}

// readFailureMarkings pairs each failure with its code and its message, given
// codes and messages that each cover the failures, refusing a message that
// holds a line break.
func readFailureMarkings(failures []string, errorCodes map[string]string, errorMessages map[string]string) mo.Result[map[string]memberMarking] {
	read := mo.Ok(map[string]memberMarking{})
	for _, failure := range failures {
		read = mo.Fold(read,
			func(members map[string]memberMarking) mo.Result[map[string]memberMarking] {
				return mo.Fold(readFailureMessage(failure, errorMessages[failure]),
					func(message failureMessage) mo.Result[map[string]memberMarking] {
						members[failure] = failureMarking{code: errorCodes[failure], message: message}
						return mo.Ok(members)
					}, mo.Err[map[string]memberMarking])
			}, mo.Err[map[string]memberMarking])
	}
	return read
}

// markFixedNonFailures marks each member the engine's runtime declares that
// is no failure, such as Executed, whatever the queries are.
func markFixedNonFailures(markings outcomeMarkings, engine databaseEngine) {
	for _, nonFailure := range engine.fixedNonFailures {
		markings.members[nonFailure] = nonFailureMarking{}
	}
}

// readBlockMarkings is the markings a block's own files carry. A block that
// imports a runtime whose block uses error codes marks its row types and the
// fixed successes its own block runtime copies declare, such as Row_Ready:
// every failure is declared, and marked, in the imported package, and mark
// writes nothing for a success the block does not declare. Any other block's
// markings come from its own error_codes and error_messages.
func readBlockMarkings(engine databaseEngine, reads interruptedReads, options pluginOptions, queryFiles []odinQueryFile) mo.Result[outcomeMarkings] {
	ownMarkings := func() mo.Result[outcomeMarkings] {
		return readOutcomeMarkings(engine, reads, options.ErrorCodes, options.ErrorMessages, queryFiles)
	}
	return mo.Fold(options.RuntimeUsesErrorCodes,
		func(runtimeUsesErrorCodes bool) mo.Result[outcomeMarkings] {
			if !runtimeUsesErrorCodes {
				return ownMarkings()
			}
			markings := outcomeMarkings{members: map[string]memberMarking{}}
			markFixedNonFailures(markings, engine)
			markRows(markings, queryFiles)
			return mo.Ok(markings)
		},
		func(error) mo.Result[outcomeMarkings] { return ownMarkings() })
}

// markRows marks each row type the queries declare as a success.
func markRows(markings outcomeMarkings, queryFiles []odinQueryFile) {
	for _, queryFile := range queryFiles {
		for _, query := range queryFile.Queries {
			markings.members[query.RowName] = nonFailureMarking{}
			markings.members[query.RowsName] = nonFailureMarking{}
		}
	}
}

// declarationLinePattern matches a top-level type declaration's own line.
var declarationLinePattern = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*) :: `)

// mark writes each marked member's marking on the lines above its
// declaration, below its comment and any attribute it already carries.
func (markings outcomeMarkings) mark(body string) string {
	if len(markings.members) == 0 {
		return body
	}
	builder := strings.Builder{}
	for line := range strings.Lines(body) {
		builder.WriteString(mo.Fold(mo.EmptyableToOption(declarationLinePattern.FindStringSubmatch(line)),
			func(match []string) string {
				marking, marked := markings.members[match[1]]
				if marked {
					return marking.lines() + line
				}
				return line
			},
			func(error) string { return line }))
	}
	return builder.String()
}
