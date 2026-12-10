package generation

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"text/template"

	"github.com/CheckPickerUpper/outcome"
	"github.com/sqlc-dev/plugin-sdk-go/plugin"
)

// QueryFilePackagesUnsupported is an engine that cannot share its query runtime.
type QueryFilePackagesUnsupported struct {
	Engine string
}

func (unsupported QueryFilePackagesUnsupported) Error() string {
	return fmt.Sprintf("plugin option %q is supported only for sqlite, not %s", "package_per_file", unsupported.Engine)
}

func (block queryBlock) renderQueryPackages(owner runtimeOwner, queryFiles []odinQueryFile) outcome.Result[[]*plugin.File] {
	switch block.engine.runtimeImport.(type) {
	case runtimeImportable:
	case ownRuntimeOnly, nil:
		return outcome.Err[[]*plugin.File](QueryFilePackagesUnsupported{Engine: block.engine.name})
	}

	statements := block
	statements.imports = slices.Clone(block.imports)
	for index, imported := range statements.imports {
		statements.imports[index].path = importFromQueryPackage(imported.path)
	}
	helpers := odinImport{alias: block.options.Package, path: ".."}
	for slices.ContainsFunc(statements.imports, func(imported odinImport) bool { return imported.alias == helpers.alias }) {
		helpers.alias += "_"
	}
	statements.imports = append(statements.imports, helpers)

	connection := importedRuntime{runtimeImport: helpers}
	switch runtime := owner.(type) {
	case importedRuntime:
		connection = importedRuntime{runtimeImport: odinImport{
			alias: runtime.runtimeImport.alias, path: importFromQueryPackage(runtime.runtimeImport.path),
		}}
	case ownRuntime:
	case splitStatementRuntime, nil:
		return outcome.Err[[]*plugin.File](outcome.UnsetResult{})
	}
	runtime := splitStatementRuntime{connection: connection, helpers: helpers}
	return outcome.Fold(statements.renderStatementPackages(runtime, queryFiles),
		func(statementFiles []*plugin.File) outcome.Result[[]*plugin.File] {
			return outcome.Fold(block.renderSharedRuntime(owner, helpers.alias, queryFiles, statementFiles),
				func(runtimeFiles []*plugin.File) outcome.Result[[]*plugin.File] {
					return outcome.Ok(slices.Concat(runtimeFiles, statementFiles))
				}, outcome.Err[[]*plugin.File])
		}, outcome.Err[[]*plugin.File])
}

func importFromQueryPackage(importPath string) string {
	if path.IsAbs(importPath) || strings.Contains(importPath, ":") {
		return importPath
	}
	return path.Join("..", importPath)
}

func (block queryBlock) renderStatementPackages(owner splitStatementRuntime, queryFiles []odinQueryFile) outcome.Result[[]*plugin.File] {
	return outcome.Fold(outcome.TupleToResult(parseEngineTemplates(block.engine, owner, block.reads).Get()),
		func(templates *template.Template) outcome.Result[[]*plugin.File] {
			keywords := loadOdinKeywords()
			rendered := outcome.Ok(make([]*plugin.File, 0, len(queryFiles)))
			for _, file := range queryFiles {
				packageName := strings.TrimSuffix(file.FileName, ".sql.odin") + "_" + block.options.Package
				rendered = outcome.Fold(rendered,
					func(files []*plugin.File) outcome.Result[[]*plugin.File] {
						return outcome.Fold(outcome.TupleToResult(packageName, keywords.checkIdentifier(file.FileName, packageName)),
							func(name string) outcome.Result[[]*plugin.File] {
								return outcome.Fold(block.renderStatements(templates, owner, name, []odinQueryFile{file}),
									func(written []*plugin.File) outcome.Result[[]*plugin.File] {
										for _, output := range written {
											output.Name = path.Join(name, output.GetName())
										}
										return outcome.Ok(append(files, written...))
									}, outcome.Err[[]*plugin.File])
							}, outcome.Err[[]*plugin.File])
					}, outcome.Err[[]*plugin.File])
			}
			return rendered
		}, outcome.Err[[]*plugin.File])
}

// helperReferences qualifies declarations supplied by the shared general
// runtime. Conversions for a project's distinct column types remain local.
func (split splitStatementRuntime) helperReferences(pieces []runtimePiece) func(string) string {
	names := map[string]struct{}{}
	for _, piece := range pieces {
		for _, name := range readOdinCode(piece.code).declarations() {
			names[name] = struct{}{}
		}
	}
	return func(name string) string {
		if _, shared := names[name]; shared {
			return split.helpers.alias + "." + name
		}
		return name
	}
}

func (block queryBlock) renderSharedRuntime(owner runtimeOwner, helperAlias string, queryFiles []odinQueryFile, statements []*plugin.File) outcome.Result[[]*plugin.File] {
	return outcome.Fold(outcome.TupleToResult(parseEngineTemplates(block.engine, owner, block.reads).Get()),
		func(templates *template.Template) outcome.Result[[]*plugin.File] {
			return outcome.Fold(block.connectionRuntime(owner, templates),
				func(connection []generatedOdinFile) outcome.Result[[]*plugin.File] {
					return block.writeSharedRuntime(templates, helperAlias, queryFiles, connection, statements)
				}, outcome.Err[[]*plugin.File])
		}, outcome.Err[[]*plugin.File])
}

func (block queryBlock) connectionRuntime(owner runtimeOwner, templates *template.Template) outcome.Result[[]generatedOdinFile] {
	switch owner.(type) {
	case ownRuntime:
		return outcome.Fold(outcome.TupleToResult(renderTemplate(templates, "query_outcomes", readQueryOutcomesModel(block.types.queryName)).Get()),
			func(outcomes string) outcome.Result[[]generatedOdinFile] {
				return outcome.Fold(outcome.TupleToResult(folderRuntimePieces(templates, block.engine, ownerRuntimeFolder).Get()),
					func(pieces []runtimePiece) outcome.Result[[]generatedOdinFile] {
						return outcome.Ok([]generatedOdinFile{
							{name: "query_outcomes.odin", build: everyBuild{}, body: outcomes},
							{name: "query_runtime.odin", build: everyBuild{}, body: joinRuntimePieces(pieces)},
						})
					}, outcome.Err[[]generatedOdinFile])
			}, outcome.Err[[]generatedOdinFile])
	case importedRuntime:
		return outcome.Ok([]generatedOdinFile{})
	case splitStatementRuntime, nil:
		return outcome.Err[[]generatedOdinFile](outcome.UnsetResult{})
	}
	return outcome.Err[[]generatedOdinFile](outcome.ForeignResult{Type: fmt.Sprintf("%T", owner)})
}

func (block queryBlock) writeSharedRuntime(templates *template.Template, helperAlias string, queryFiles []odinQueryFile, connection []generatedOdinFile, statements []*plugin.File) outcome.Result[[]*plugin.File] {
	return outcome.Fold(outcome.TupleToResult(folderRuntimePieces(templates, block.engine, blockRuntimeFolder).Get()),
		func(pieces []runtimePiece) outcome.Result[[]*plugin.File] {
			helpers := sharedHelperFiles(helperAlias, pieces, connection, statements)
			return outcome.Fold(outcome.TupleToResult(readBlockMarkings(block.engine, block.reads, block.options, queryFiles).Get()),
				func(markings outcomeMarkings) outcome.Result[[]*plugin.File] {
					for index, helper := range helpers {
						helpers[index].body = markings.mark(helper.body)
					}
					return block.writePackage(helpers, block.options.Package)
				}, outcome.Err[[]*plugin.File])
		}, outcome.Err[[]*plugin.File])
}

func sharedHelperFiles(helperAlias string, pieces []runtimePiece, connection []generatedOdinFile, statements []*plugin.File) []generatedOdinFile {
	users := slices.Clone(connection)
	exported := map[string]struct{}{}
	qualified := regexp.MustCompile(`\b` + regexp.QuoteMeta(helperAlias) + `\.([A-Za-z_][A-Za-z0-9_]*)`)
	for _, statement := range statements {
		source := string(statement.GetContents())
		var build fileBuild = everyBuild{}
		if strings.HasPrefix(source, testBuildOnly{}.conditionLine()) {
			build = testBuildOnly{}
		}
		users = append(users, generatedOdinFile{name: statement.GetName(), build: build, body: source})
		for _, use := range qualified.FindAllStringSubmatch(readOdinCode(source).text, -1) {
			exported[use[1]] = struct{}{}
		}
	}

	files := slices.Clone(connection)
	for _, helpers := range runtimeFiles(pieces, users) {
		helpers.body = exportSharedHelpers(helpers.body, exported)
		index := slices.IndexFunc(files, func(file generatedOdinFile) bool { return file.name == helpers.name })
		if index < 0 {
			files = append(files, helpers)
		} else {
			files[index].body += "\n" + helpers.body
		}
	}
	return files
}

// A helper called by a statement package is public. Helpers used only by
// other runtime procedures keep their private declarations.
func exportSharedHelpers(code string, exported map[string]struct{}) string {
	return attributedDeclarationPattern.ReplaceAllStringFunc(code, func(declaration string) string {
		match := attributedDeclarationPattern.FindStringSubmatch(declaration)
		if _, used := exported[match[2]]; used {
			return strings.NewReplacer("@(private)\n", "", "@(private, ", "@(").Replace(declaration)
		}
		return declaration
	})
}
