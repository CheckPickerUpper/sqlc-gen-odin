package generation

import (
	"fmt"
	"slices"
	"strings"
	"text/template"

	"github.com/samber/mo"
)

// runtimeOwner is the package that declares a block's outcome types and the
// runtime that must be one copy for every block, such as prepare_statement
// and its kept statements: the block's own, or another generated package the
// block imports through the runtime_import option.
//
//sumtype:decl
type runtimeOwner interface {
	// qualified is how the block's generated code names one declaration the
	// owner exports, such as Query_Error or prepare_statement.
	qualified(name string) string
	// runtimeFolders is the engine's runtime folders whose pieces the block
	// writes into its own runtime files.
	runtimeFolders() []string
}

// ownRuntime is a block that writes query_outcomes.odin and every runtime
// piece its statements use into its own package.
type ownRuntime struct{}

// importedRuntime is a block that names its outcome types and the owner
// runtime through the package it imports, and writes only its own copies of
// the block runtime.
type importedRuntime struct {
	runtimeImport odinImport
}

// splitStatementRuntime imports the connection runtime and the helpers shared
// by all statement packages generated from the same block.
type splitStatementRuntime struct {
	connection importedRuntime
	helpers    odinImport
}

func (ownRuntime) qualified(name string) string { return name }

func (imported importedRuntime) qualified(name string) string {
	return imported.runtimeImport.alias + "." + name
}

func (split splitStatementRuntime) qualified(name string) string {
	return split.connection.qualified(name)
}

func (ownRuntime) runtimeFolders() []string {
	return []string{ownerRuntimeFolder, blockRuntimeFolder}
}

func (importedRuntime) runtimeFolders() []string { return []string{blockRuntimeFolder} }

func (splitStatementRuntime) runtimeFolders() []string { return []string{} }

// runtimeExports is every public name the package that owns a block's
// runtime declares: its outcome types and its owner runtime declarations.
type runtimeExports struct {
	engine string
	names  []string
}

// RuntimeNameNotExportedError is a template that names, through fromRuntime,
// a declaration the package owning the runtime does not export, such as a
// block runtime helper every package writes its own private copy of.
type RuntimeNameNotExportedError struct {
	Engine string
	Name   string
}

// Error names the declaration and the engine whose templates name it.
func (unexported RuntimeNameNotExportedError) Error() string {
	return fmt.Sprintf("the %s templates name %s through fromRuntime, but the package that owns the runtime does not export it; name a block runtime helper unqualified, because every block writes its own copy", unexported.Engine, unexported.Name)
}

// readRuntimeExports reads the public declarations of the engine's outcome
// types and owner runtime pieces, rendered with templates whose fromRuntime
// names every declaration unqualified. The type of a query's name changes no
// declaration's name, so they are read with the plain one.
func readRuntimeExports(templates *template.Template, engine databaseEngine) mo.Result[runtimeExports] {
	return mo.Fold(renderTemplate(templates, "query_outcomes", readQueryOutcomesModel(plainQueryName{})),
		func(outcomes string) mo.Result[runtimeExports] {
			return mo.Fold(folderRuntimePieces(templates, engine, ownerRuntimeFolder),
				func(pieces []runtimePiece) mo.Result[runtimeExports] {
					names := readOdinCode(outcomes).publicDeclarations()
					for _, piece := range pieces {
						names = append(names, readOdinCode(piece.code).publicDeclarations()...)
					}
					return mo.Ok(runtimeExports{engine: engine.name, names: names})
				}, mo.Err[runtimeExports])
		}, mo.Err[runtimeExports])
}

// fromRuntime is the template function that names one exported declaration
// as the owner names it for the block, and refuses a name the owner does not
// export, so no template can name another package's private copy.
func (exports runtimeExports) fromRuntime(owner runtimeOwner) func(name string) (string, error) {
	return func(name string) (string, error) {
		if !slices.Contains(exports.names, name) {
			return "", RuntimeNameNotExportedError{Engine: exports.engine, Name: name}
		}
		return owner.qualified(name), nil
	}
}

// runtimeImportSupport is whether an engine's templates can name their
// runtime through another package.
//
//sumtype:decl
type runtimeImportSupport interface {
	isRuntimeImportSupport()
}

// runtimeImportable is an engine whose templates name every declaration the
// runtime's owner exports through fromRuntime.
type runtimeImportable struct{}

// ownRuntimeOnly is an engine whose templates name the runtime unqualified,
// so its runtime is always the block's own.
type ownRuntimeOnly struct{}

func (runtimeImportable) isRuntimeImportSupport() {}
func (ownRuntimeOnly) isRuntimeImportSupport()    {}

// UnsupportedRuntimeImportError is the runtime_import option on an engine
// whose generated code cannot name another package's runtime.
type UnsupportedRuntimeImportError struct {
	Engine string
}

// Error names the option and the engine.
func (unsupported UnsupportedRuntimeImportError) Error() string {
	return fmt.Sprintf("plugin option \"runtime_import\" is supported only for sqlite, not %s", unsupported.Engine)
}

// RuntimeImportAliasError is a runtime_import whose last path element, the
// name the generated code would import the package as, cannot be that name.
type RuntimeImportAliasError struct {
	Path    string
	Alias   string
	Refusal RuntimeImportAliasRefusal
}

// Error names the import path, the name it would be imported as, and why
// that name cannot be used.
func (refused RuntimeImportAliasError) Error() string {
	return fmt.Sprintf("plugin option \"runtime_import\" %q would be imported as %s, %s; import it by a path whose last element is another name", refused.Path, refused.Alias, refused.Refusal.reason())
}

// RuntimeImportAliasRefusal is why a runtime_import's name cannot be used.
//
//sumtype:decl
type RuntimeImportAliasRefusal interface {
	reason() string
}

// AliasNotIdentifier is a name that is not an Odin identifier.
type AliasNotIdentifier struct{}

// AliasIsKeyword is a name that is an Odin keyword.
type AliasIsKeyword struct{}

// AliasAlreadyImported is the name the generated code already imports
// another package as.
type AliasAlreadyImported struct{}

func (AliasNotIdentifier) reason() string { return "which is not an Odin identifier" }
func (AliasIsKeyword) reason() string     { return "which is an Odin keyword" }
func (AliasAlreadyImported) reason() string {
	return "which the generated code already imports another package as"
}

// readRuntimeOwner is the block's own runtime when runtime_import is unset,
// and otherwise the package it names, imported by its last path element.
func readRuntimeOwner(runtimeImportPath string, engine databaseEngine, keywords odinKeywords, takenAliases []string) mo.Result[runtimeOwner] {
	if runtimeImportPath == "" {
		return mo.Ok[runtimeOwner](ownRuntime{})
	}
	switch engine.runtimeImport.(type) {
	case runtimeImportable:
		alias := runtimeImportPath[strings.LastIndexAny(runtimeImportPath, ":/")+1:]
		if !odinIdentifierPattern.MatchString(alias) {
			return mo.Err[runtimeOwner](RuntimeImportAliasError{Path: runtimeImportPath, Alias: alias, Refusal: AliasNotIdentifier{}})
		}
		if slices.Contains(keywords.words, alias) {
			return mo.Err[runtimeOwner](RuntimeImportAliasError{Path: runtimeImportPath, Alias: alias, Refusal: AliasIsKeyword{}})
		}
		if slices.Contains(takenAliases, alias) {
			return mo.Err[runtimeOwner](RuntimeImportAliasError{Path: runtimeImportPath, Alias: alias, Refusal: AliasAlreadyImported{}})
		}
		return mo.Ok[runtimeOwner](importedRuntime{runtimeImport: odinImport{alias: alias, path: runtimeImportPath}})
	case ownRuntimeOnly:
	case nil:
	}
	return mo.Err[runtimeOwner](UnsupportedRuntimeImportError{Engine: engine.name})
}

// runtimeImports is the import the block's files need for its runtime: the
// imported package, or none for a block that owns its runtime.
func runtimeImports(owner runtimeOwner) []odinImport {
	switch imported := owner.(type) {
	case importedRuntime:
		return []odinImport{imported.runtimeImport}
	case splitStatementRuntime:
		return withPackageImports([]odinImport{imported.connection.runtimeImport}, []odinImport{imported.helpers})
	case ownRuntime:
	case nil:
	}
	return []odinImport{}
}
