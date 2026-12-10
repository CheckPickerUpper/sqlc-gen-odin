package generation

import (
	_ "embed"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

//go:embed odin_keywords.txt
var odinKeywordsFile string

// odinIdentifierPattern is the shape of an identifier this plugin writes into Odin code.
var odinIdentifierPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// InvalidNameError is a name from the schema or the queries that cannot become an Odin identifier.
type InvalidNameError struct {
	Source string
	Name   string
	Reason string
}

// Error names where the name came from, the name, and why it cannot be used.
func (invalidName InvalidNameError) Error() string {
	return fmt.Sprintf("%s %q %s", invalidName.Source, invalidName.Name, invalidName.Reason)
}

// odinKeywords is the set of Odin keywords, read from odin_keywords.txt.
type odinKeywords struct {
	words []string
}

// loadOdinKeywords reads the embedded keyword list, one keyword per line.
func loadOdinKeywords() odinKeywords {
	return odinKeywords{words: strings.Fields(odinKeywordsFile)}
}

// checkIdentifier refuses a name that is not an Odin identifier or is an Odin keyword.
func (keywords odinKeywords) checkIdentifier(source string, name string) error {
	if !odinIdentifierPattern.MatchString(name) {
		return InvalidNameError{Source: source, Name: name, Reason: "is not an Odin identifier; give it a name of letters, digits and underscores with an alias in SQL"}
	}
	if slices.Contains(keywords.words, name) {
		return InvalidNameError{Source: source, Name: name, Reason: "is an Odin keyword; rename it with an alias in SQL"}
	}
	return nil
}

// nameWords splits a SQL or sqlc name into lowercase words at underscores,
// hyphens, spaces and other punctuation, and at changes of case and between
// capitals that follow a lowercase letter or digit: "GetAuthorByID" is get,
// author, by, id, and "md5_hash" stays md5, hash.
func nameWords(name string) []string {
	words := []string{}
	current := []rune{}
	runes := []rune(name)
	flush := func() {
		if len(current) > 0 {
			words = append(words, strings.ToLower(string(current)))
			current = []rune{}
		}
	}
	for position, character := range runes {
		if !unicode.IsLetter(character) && !unicode.IsDigit(character) {
			flush()
			continue
		}
		if position > 0 && len(current) > 0 && startsWord(runes, position) {
			flush()
		}
		current = append(current, character)
	}
	flush()
	return words
}

// startsWord reports whether the letter or digit at position begins a new
// word: a capital after a lowercase letter or digit, or the last capital of a
// run followed by a lowercase letter.
func startsWord(runes []rune, position int) bool {
	previous := runes[position-1]
	character := runes[position]
	switch {
	case unicode.IsUpper(character) && (unicode.IsLower(previous) || unicode.IsDigit(previous)):
		return true
	case unicode.IsUpper(character) && unicode.IsUpper(previous) && position+1 < len(runes) && unicode.IsLower(runes[position+1]):
		return true
	}
	return false
}

// snakeCase writes a name as Odin writes procedures and fields: get_author_by_id.
func snakeCase(name string) string {
	return strings.Join(nameWords(name), "_")
}

// adaCase writes a name as Odin writes types and enum members: Get_Author_By_Id.
func adaCase(name string) string {
	words := nameWords(name)
	for position, word := range words {
		runes := []rune(word)
		runes[0] = unicode.ToUpper(runes[0])
		words[position] = string(runes)
	}
	return strings.Join(words, "_")
}

// screamingCase writes a name as Odin writes constants: GET_AUTHOR_BY_ID.
func screamingCase(name string) string {
	return strings.ToUpper(snakeCase(name))
}
