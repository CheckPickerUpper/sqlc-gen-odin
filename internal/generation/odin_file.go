package generation

import (
	"cmp"
	_ "embed"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/samber/mo"
)

//go:embed core_imports.txt
var coreImportsFile string

// odinImport is one package a generated file may import: the name the code
// calls it by and its import path.
type odinImport struct {
	alias string
	path  string
}

// CoreImportLineError is a line of core_imports.txt without one alias and one path.
type CoreImportLineError struct {
	Line string
}

// Error names the line and the two fields it must hold.
func (invalid CoreImportLineError) Error() string {
	return fmt.Sprintf("core_imports.txt line %q: want `alias path`", invalid.Line)
}

// loadCoreImports reads core_imports.txt: one `alias path` per line for each
// core package a template may call.
func loadCoreImports() mo.Result[[]odinImport] {
	imports := []odinImport{}
	for line := range strings.Lines(coreImportsFile) {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return mo.Err[[]odinImport](CoreImportLineError{Line: strings.TrimSpace(line)})
		}
		imports = append(imports, odinImport{alias: fields[0], path: fields[1]})
	}
	return mo.Ok(imports)
}

// odinCodeWithoutTextPattern matches the comments and string literals of Odin
// code, which may mention any name without using it.
var odinCodeWithoutTextPattern = regexp.MustCompile("//[^\n]*|\"(?:[^\"\\\\\n]|\\\\.)*\"|`[^`]*`")

// odinCode is generated Odin code with its comments and string literals
// blanked, so the names it uses can be read from it.
type odinCode struct {
	text string
}

// readOdinCode blanks the comments and string literals of generated Odin code.
func readOdinCode(source string) odinCode {
	return odinCode{text: odinCodeWithoutTextPattern.ReplaceAllString(source, " ")}
}

// odinWordPattern matches one whole word of Odin code: a run of the
// characters `\b` counts as word characters, so a name is used exactly when
// one of these runs equals it.
var odinWordPattern = regexp.MustCompile(`[A-Za-z0-9_]+`)

// odinWords is every whole word a piece of Odin code holds, read once so each
// name it is asked about is one lookup.
type odinWords struct {
	words map[string]bool
}

// words reads every whole word of the code.
func (code odinCode) words() odinWords {
	words := map[string]bool{}
	for _, word := range odinWordPattern.FindAllString(code.text, -1) {
		words[word] = true
	}
	return odinWords{words: words}
}

// uses reports whether the code names an identifier, as a whole word.
func (words odinWords) uses(name string) bool {
	return words.words[name]
}

// usesPackage reports whether the code calls into a package by its alias.
func (code odinCode) usesPackage(alias string) bool {
	return regexp.MustCompile(`\b` + regexp.QuoteMeta(alias) + `\.`).MatchString(code.text)
}

// topLevelDeclarationPattern matches a declaration at the start of a line,
// a constant or type such as `Mood :: enum {` or a variable such as `MOOD_TEXT := [Mood]string {`.
var topLevelDeclarationPattern = regexp.MustCompile(`(?m)^([A-Za-z_][A-Za-z0-9_]*) (?:::|:=)`)

// declarations lists the names the code declares at the top level.
func (code odinCode) declarations() []string {
	names := []string{}
	for _, match := range topLevelDeclarationPattern.FindAllStringSubmatch(code.text, -1) {
		names = append(names, match[1])
	}
	return names
}

// attributedDeclarationPattern matches a top-level declaration with the
// attribute lines right above it, such as `@(private, require_results)`.
var attributedDeclarationPattern = regexp.MustCompile(`(?m)((?:^@\([^)\n]*\)\n)*)^([A-Za-z_][A-Za-z0-9_]*) (?:::|:=)`)

// privateAttributePattern matches the private attribute in an attribute
// list, alone, with a value as in `private="file"`, or beside others.
var privateAttributePattern = regexp.MustCompile(`[(,]\s*private\b`)

// publicDeclarations lists the names the code declares at the top level
// without the private attribute, so another package can name them.
func (code odinCode) publicDeclarations() []string {
	names := []string{}
	for _, match := range attributedDeclarationPattern.FindAllStringSubmatch(code.text, -1) {
		if !privateAttributePattern.MatchString(match[1]) {
			names = append(names, match[2])
		}
	}
	return names
}

// generatedOdinFile is one file the plugin writes, before its header and imports.
type generatedOdinFile struct {
	name  string
	build fileBuild
	body  string
}

// DuplicateDeclarationError is one name declared twice across the generated files.
type DuplicateDeclarationError struct {
	Name       string
	FirstFile  string
	SecondFile string
}

// Error names the declaration and both files that declare it.
func (duplicate DuplicateDeclarationError) Error() string {
	return fmt.Sprintf("generated name %s is declared in both %s and %s; rename the query, table or type it comes from", duplicate.Name, duplicate.FirstFile, duplicate.SecondFile)
}

// checkDeclarationsUnique refuses generated files that declare one name twice.
func checkDeclarationsUnique(files []generatedOdinFile) error {
	declaredIn := map[string]string{}
	for _, file := range files {
		for _, name := range readOdinCode(file.body).declarations() {
			if firstFile, taken := declaredIn[name]; taken {
				return DuplicateDeclarationError{Name: name, FirstFile: firstFile, SecondFile: file.name}
			}
			declaredIn[name] = file.name
		}
	}
	return nil
}

// runtimePiece is one declaration group the runtime file may hold, such as a
// read helper, kept only when other generated code uses one of its names.
type runtimePiece struct {
	name string
	code string
}

// selectRuntimePieces keeps the pieces the other files use, and the pieces
// those pieces use in turn, in piece name order.
func selectRuntimePieces(pieces []runtimePiece, users []string) []runtimePiece {
	declared := map[string][]string{}
	for _, piece := range pieces {
		declared[piece.name] = readOdinCode(piece.code).declarations()
	}
	selected := map[string]bool{}
	pending := slices.Clone(users)
	for len(pending) > 0 {
		words := readOdinCode(pending[0]).words()
		pending = pending[1:]
		for _, piece := range pieces {
			if selected[piece.name] {
				continue
			}
			if slices.ContainsFunc(declared[piece.name], words.uses) {
				selected[piece.name] = true
				pending = append(pending, piece.code)
			}
		}
	}
	kept := []runtimePiece{}
	for _, piece := range pieces {
		if selected[piece.name] {
			kept = append(kept, piece)
		}
	}
	slices.SortFunc(kept, func(left runtimePiece, right runtimePiece) int { return cmp.Compare(left.name, right.name) })
	return kept
}

// writeOdinFile puts the build's condition line, the header, the package
// line and the imports the body uses in front of a generated file's body.
func writeOdinFile(file generatedOdinFile, packageName string, sqlcVersion string, imports []odinImport) []byte {
	code := readOdinCode(file.body)
	builder := strings.Builder{}
	builder.WriteString(file.build.conditionLine())
	fmt.Fprintf(&builder, "// Code generated by sqlc-gen-odin from sqlc %s. DO NOT EDIT.\n\npackage %s\n\n", sqlcVersion, packageName)
	used := 0
	for _, candidate := range imports {
		if code.usesPackage(candidate.alias) {
			fmt.Fprintf(&builder, "import %s %q\n", candidate.alias, candidate.path)
			used++
		}
	}
	if used > 0 {
		builder.WriteString("\n")
	}
	builder.WriteString(strings.TrimLeft(file.body, "\n"))
	return []byte(builder.String())
}
