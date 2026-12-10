// Package generation turns sqlc's checked queries and catalog into Odin code
// for the PostgreSQL and SQLite bindings.
package generation

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"text/template"

	"github.com/CheckPickerUpper/outcome"
	"github.com/samber/mo"
	"github.com/sqlc-dev/plugin-sdk-go/plugin"
)

//go:embed templates
var templateFiles embed.FS

// UnsupportedCommandError is a query command, such as :copyfrom, that has no Odin template.
type UnsupportedCommandError struct {
	Query     string
	Command   string
	Engine    string
	Supported []string
}

// Error names the query and its command.
func (unsupported UnsupportedCommandError) Error() string {
	return fmt.Sprintf("query %q: command :%s is not supported for %s; use :%s", unsupported.Query, unsupported.Command, unsupported.Engine, strings.Join(unsupported.Supported, ", :"))
}

// Generate is the sqlc plugin entry point: it answers one generate request
// with the Odin files for its queries, or with the first reason it cannot.
func Generate(_ context.Context, request *plugin.GenerateRequest) outcome.Result[*plugin.GenerateResponse] {
	return outcome.Fold(outcome.TupleToResult(findEngine(request.GetSettings().GetEngine()).Get()),
		func(engine databaseEngine) outcome.Result[*plugin.GenerateResponse] {
			keywords := loadOdinKeywords()
			return outcome.Fold(outcome.TupleToResult(readPluginOptions(request, keywords).Get()),
				func(options pluginOptions) outcome.Result[*plugin.GenerateResponse] {
					return outcome.Fold(outcome.TupleToResult(engine.interruptedReads.chosen(engine.name, options.InterruptedReads).Get()),
						func(reads interruptedReads) outcome.Result[*plugin.GenerateResponse] {
							return outcome.Fold(withEnumColumns(options.ColumnTypes, options.EnumColumns, engine, request.GetCatalog(), request.GetQueries()),
								func(declarations map[string]columnTypeOption) outcome.Result[*plugin.GenerateResponse] {
									return outcome.Fold(outcome.TupleToResult(readQueryModelBuilder(request, engine, keywords, declarations).Get()),
										func(builder queryModelBuilder) outcome.Result[*plugin.GenerateResponse] {
											return outcome.Fold(outcome.TupleToResult(builder.buildQueryFiles(request.GetQueries()).Get()),
												func(queryFiles []odinQueryFile) outcome.Result[*plugin.GenerateResponse] {
													return renderResponse(request, engine, reads, options, blockTypes{enums: builder.enums, distinct: builder.columnTypes.distinct, queryName: plainQueryName{}}, queryFiles)
												}, outcome.Err[*plugin.GenerateResponse])
										}, outcome.Err[*plugin.GenerateResponse])
								}, outcome.Err[*plugin.GenerateResponse])
						}, outcome.Err[*plugin.GenerateResponse])
				}, outcome.Err[*plugin.GenerateResponse])
		}, outcome.Err[*plugin.GenerateResponse])
}

// blockTypes is the types a block declares or imports beyond the type
// table's: the enums of its catalog and the distinct types its column_types
// declare, each with helpers the block's runtime files may hold, and the
// type its Query_Error holds a query's name as.
type blockTypes struct {
	enums     sqlEnums
	distinct  distinctTypeSet
	queryName queryNameType
}

// withQueryName is the types with the query name type the block's options
// choose.
func (types blockTypes) withQueryName(queryName queryNameType) blockTypes {
	return blockTypes{enums: types.enums, distinct: types.distinct, queryName: queryName}
}

// renderResponse writes the model as Odin files, refusing a distinct type's
// qualifier that another import already uses and duplicate declarations
// before it adds each file's header and imports.
func renderResponse(request *plugin.GenerateRequest, engine databaseEngine, reads interruptedReads, options pluginOptions, types blockTypes, queryFiles []odinQueryFile) outcome.Result[*plugin.GenerateResponse] {
	return outcome.Fold(outcome.TupleToResult(loadCoreImports().Get()),
		func(coreImports []odinImport) outcome.Result[*plugin.GenerateResponse] {
			imports := slices.Concat(coreImports, []odinImport{{alias: engine.bindingAlias, path: options.BindingImport}})
			takenAliases := []string{}
			for _, taken := range imports {
				takenAliases = append(takenAliases, taken.alias)
			}
			return outcome.Fold(outcome.TupleToResult(readRuntimeOwner(options.RuntimeImport, engine, loadOdinKeywords(), takenAliases).Get()),
				func(owner runtimeOwner) outcome.Result[*plugin.GenerateResponse] {
					blockImports := slices.Concat(imports, runtimeImports(owner))
					blockAliases := []string{}
					for _, taken := range blockImports {
						blockAliases = append(blockAliases, taken.alias)
					}
					return outcome.Fold(outcome.TupleToResult(owner, types.distinct.checkAliasesFree(blockAliases)),
						func(checkedOwner runtimeOwner) outcome.Result[*plugin.GenerateResponse] {
							return outcome.Fold(outcome.TupleToResult(readQueryNameType(options.QueryNameType, loadOdinKeywords(), blockAliases, types.distinct).Get()),
								func(queryName queryNameType) outcome.Result[*plugin.GenerateResponse] {
									fileImports := withPackageImports(slices.Concat(blockImports, types.distinct.imports()), queryName.packageImports())
									block := queryBlock{engine: engine, reads: reads, options: options, types: types.withQueryName(queryName), imports: fileImports, sqlcVersion: request.GetSqlcVersion()}
									return outcome.Fold(block.render(checkedOwner, queryFiles),
										func(files []*plugin.File) outcome.Result[*plugin.GenerateResponse] {
											return outcome.Ok(&plugin.GenerateResponse{Files: files})
										}, outcome.Err[*plugin.GenerateResponse])
								}, outcome.Err[*plugin.GenerateResponse])
						}, outcome.Err[*plugin.GenerateResponse])
				}, outcome.Err[*plugin.GenerateResponse])
		}, outcome.Err[*plugin.GenerateResponse])
}

type queryBlock struct {
	engine      databaseEngine
	reads       interruptedReads
	options     pluginOptions
	types       blockTypes
	imports     []odinImport
	sqlcVersion string
}

func (block queryBlock) render(owner runtimeOwner, queryFiles []odinQueryFile) outcome.Result[[]*plugin.File] {
	if block.options.PackagePerFile {
		return block.renderQueryPackages(owner, queryFiles)
	}
	return outcome.Fold(outcome.TupleToResult(parseEngineTemplates(block.engine, owner, block.reads).Get()),
		func(templates *template.Template) outcome.Result[[]*plugin.File] {
			return block.renderStatements(templates, owner, block.options.Package, queryFiles)
		}, outcome.Err[[]*plugin.File])
}

func (block queryBlock) renderStatements(templates *template.Template, owner runtimeOwner, packageName string, queryFiles []odinQueryFile) outcome.Result[[]*plugin.File] {
	return outcome.Fold(outcome.TupleToResult(renderMarkedFiles(templates, block.engine, block.reads, owner, block.options, block.types, queryFiles).Get()),
		func(files []generatedOdinFile) outcome.Result[[]*plugin.File] {
			return block.writePackage(files, packageName)
		}, outcome.Err[[]*plugin.File])
}

func (block queryBlock) writePackage(files []generatedOdinFile, packageName string) outcome.Result[[]*plugin.File] {
	return outcome.Fold(outcome.TupleToResult(files, checkDeclarationsUnique(files)),
		func(checkedFiles []generatedOdinFile) outcome.Result[[]*plugin.File] {
			written := make([]*plugin.File, 0, len(checkedFiles))
			for _, file := range checkedFiles {
				written = append(written, &plugin.File{Name: file.name, Contents: writeOdinFile(file, packageName, block.sqlcVersion, block.imports)})
			}
			return outcome.Ok(written)
		}, outcome.Err[[]*plugin.File])
}

// renderMarkedFiles renders the files and writes each outcome member's
// attribute above it when the block gives error codes or its imported
// runtime uses them.
func renderMarkedFiles(templates *template.Template, engine databaseEngine, reads interruptedReads, owner runtimeOwner, options pluginOptions, types blockTypes, queryFiles []odinQueryFile) mo.Result[[]generatedOdinFile] {
	return mo.Fold(readBlockMarkings(engine, reads, options, queryFiles),
		func(markings outcomeMarkings) mo.Result[[]generatedOdinFile] {
			return mo.Fold(renderFiles(templates, engine, owner, types, queryFiles),
				func(files []generatedOdinFile) mo.Result[[]generatedOdinFile] {
					marked := []generatedOdinFile{}
					for _, file := range files {
						marked = append(marked, generatedOdinFile{name: file.name, build: file.build, body: markings.mark(file.body)})
					}
					return mo.Ok(marked)
				}, mo.Err[[]generatedOdinFile])
		}, mo.Err[[]generatedOdinFile])
}

// parseEngineTemplates parses the engine's templates and the templates every
// engine shares, with fromRuntime, which names one declaration the runtime's
// owner exports as the block's code must: unqualified in the package that
// declares it, and through the imported package otherwise; and countsRows,
// which says whether the block's queries report a read that stops part way
// as Read_Stopped. The owner's exports are read from a first parse whose
// fromRuntime names every declaration unqualified.
func parseEngineTemplates(engine databaseEngine, owner runtimeOwner, reads interruptedReads) mo.Result[*template.Template] {
	unqualified := func(name string) (string, error) { return name, nil }
	localHelper := func(name string) string { return name }
	return mo.Fold(parseTemplatesWith(engine, reads, unqualified, localHelper),
		func(unchecked *template.Template) mo.Result[*template.Template] {
			return mo.Fold(readRuntimeExports(unchecked, engine),
				func(exports runtimeExports) mo.Result[*template.Template] {
					fromRuntime := exports.fromRuntime(owner)
					switch split := owner.(type) {
					case splitStatementRuntime:
						return mo.Fold(folderRuntimePieces(unchecked, engine, blockRuntimeFolder),
							func(pieces []runtimePiece) mo.Result[*template.Template] {
								return parseTemplatesWith(engine, reads, fromRuntime, split.helperReferences(pieces))
							}, mo.Err[*template.Template])
					case ownRuntime, importedRuntime, nil:
						return parseTemplatesWith(engine, reads, fromRuntime, localHelper)
					}
					return mo.Err[*template.Template](outcome.ForeignResult{Type: fmt.Sprintf("%T", owner)})
				}, mo.Err[*template.Template])
		}, mo.Err[*template.Template])
}

func parseTemplatesWith(engine databaseEngine, reads interruptedReads, fromRuntime func(name string) (string, error), fromQueryRuntime func(string) string) mo.Result[*template.Template] {
	return mo.TupleToResult(template.New(engine.name).Funcs(template.FuncMap{
		"fromRuntime": fromRuntime, "fromQueryRuntime": fromQueryRuntime, "countsRows": reads.countsRows,
	}).ParseFS(templateFiles, "templates/*.odin.tmpl", "templates/"+engine.name+"/*.odin.tmpl"))
}

// renderFiles renders the outcome types, the enums, one file per SQL query
// file, the destroy_result group over every query's destroyer, and the
// runtime helpers those files use, each in the build of the files that use it.
// A block whose runtime another package owns renders no outcome types, and
// of the runtime only its own copies of the block runtime.
func renderFiles(templates *template.Template, engine databaseEngine, owner runtimeOwner, types blockTypes, queryFiles []odinQueryFile) mo.Result[[]generatedOdinFile] {
	enums := types.enums
	outcome := mo.Ok([]generatedOdinFile{})
	switch owner.(type) {
	case ownRuntime:
		outcome = mo.Fold(renderTemplate(templates, "query_outcomes", readQueryOutcomesModel(types.queryName)),
			func(body string) mo.Result[[]generatedOdinFile] {
				return mo.Ok([]generatedOdinFile{{name: "query_outcomes.odin", build: everyBuild{}, body: body}})
			}, mo.Err[[]generatedOdinFile])
	case importedRuntime, splitStatementRuntime:
	case nil:
	}
	if len(enums.ordered) > 0 {
		outcome = mo.Fold(outcome,
			func(files []generatedOdinFile) mo.Result[[]generatedOdinFile] {
				return mo.Fold(renderTemplate(templates, "enums", enums.ordered),
					func(body string) mo.Result[[]generatedOdinFile] {
						return mo.Ok(append(files, generatedOdinFile{name: "enums.odin", build: everyBuild{}, body: body}))
					}, mo.Err[[]generatedOdinFile])
			}, mo.Err[[]generatedOdinFile])
	}
	group := destroyResultGroup{Name: destroyResultGroupName, EveryBuild: []string{}, TestBuildOnly: []string{}}
	for _, queryFile := range queryFiles {
		outcome = mo.Fold(outcome,
			func(files []generatedOdinFile) mo.Result[[]generatedOdinFile] {
				return mo.Fold(renderQueryFile(templates, engine, queryFile),
					func(body string) mo.Result[[]generatedOdinFile] {
						return mo.Ok(append(files, generatedOdinFile{name: queryFile.FileName, build: queryFile.Build, body: body}))
					}, mo.Err[[]generatedOdinFile])
			}, mo.Err[[]generatedOdinFile])
		group = group.with(queryFile)
	}
	if len(group.EveryBuild)+len(group.TestBuildOnly) > 0 {
		outcome = mo.Fold(outcome,
			func(files []generatedOdinFile) mo.Result[[]generatedOdinFile] {
				return mo.Fold(renderTemplate(templates, "destroy_result_group", group),
					func(body string) mo.Result[[]generatedOdinFile] {
						return mo.Ok(append(files, generatedOdinFile{name: destroyResultGroupName + ".odin", build: everyBuild{}, body: body}))
					}, mo.Err[[]generatedOdinFile])
			}, mo.Err[[]generatedOdinFile])
	}
	return mo.Fold(outcome,
		func(files []generatedOdinFile) mo.Result[[]generatedOdinFile] {
			return mo.Fold(runtimePieces(templates, engine, owner, types),
				func(pieces []runtimePiece) mo.Result[[]generatedOdinFile] {
					return mo.Ok(append(files, runtimeFiles(pieces, files)...))
				}, mo.Err[[]generatedOdinFile])
		}, mo.Err[[]generatedOdinFile])
}

// destroyResultGroupName is the name of the procedure group over every
// query's destroyer, and of the file that declares it.
const destroyResultGroupName = "destroy_result"

// destroyResultGroup is the destroyers the destroy_result group names: those
// of queries every build holds, and those only `odin test` builds hold, which
// the group names only under `when ODIN_TEST`.
type destroyResultGroup struct {
	Name          string
	EveryBuild    []string
	TestBuildOnly []string
}

// with is the group that also names the destroyers of a query file's queries.
func (group destroyResultGroup) with(queryFile odinQueryFile) destroyResultGroup {
	destroyers := []string{}
	for _, query := range queryFile.Queries {
		destroyers = append(destroyers, query.DestroyName())
	}
	switch queryFile.Build.(type) {
	case everyBuild:
		return destroyResultGroup{Name: group.Name, EveryBuild: append(slices.Clone(group.EveryBuild), destroyers...), TestBuildOnly: group.TestBuildOnly}
	case testBuildOnly:
		return destroyResultGroup{Name: group.Name, EveryBuild: group.EveryBuild, TestBuildOnly: append(slices.Clone(group.TestBuildOnly), destroyers...)}
	case nil:
	}
	return group
}

// runtimeFiles is the runtime helpers the files use: query_runtime.odin with
// those a file every build compiles uses, and query_runtime_test.odin, built
// only by `odin test`, with those only test-only files use, so a normal build
// declares no helper it never calls.
func runtimeFiles(pieces []runtimePiece, files []generatedOdinFile) []generatedOdinFile {
	everyBuildUsers := []string{}
	allUsers := []string{}
	for _, file := range files {
		allUsers = append(allUsers, file.body)
		switch file.build.(type) {
		case everyBuild:
			everyBuildUsers = append(everyBuildUsers, file.body)
		case testBuildOnly:
		case nil:
		}
	}
	everyBuildPieces := selectRuntimePieces(pieces, everyBuildUsers)
	testOnlyPieces := slices.DeleteFunc(selectRuntimePieces(pieces, allUsers), func(piece runtimePiece) bool {
		return slices.ContainsFunc(everyBuildPieces, func(kept runtimePiece) bool { return kept.name == piece.name })
	})
	runtime := []generatedOdinFile{}
	for _, part := range []generatedOdinFile{
		{name: "query_runtime.odin", build: everyBuild{}, body: joinRuntimePieces(everyBuildPieces)},
		{name: "query_runtime_test.odin", build: testBuildOnly{}, body: joinRuntimePieces(testOnlyPieces)},
	} {
		if part.body != "" {
			runtime = append(runtime, part)
		}
	}
	return runtime
}

// joinRuntimePieces is the body of a runtime file holding the pieces, or
// nothing when there are none.
func joinRuntimePieces(pieces []runtimePiece) string {
	if len(pieces) == 0 {
		return ""
	}
	code := []string{}
	for _, piece := range pieces {
		code = append(code, strings.TrimSpace(piece.code))
	}
	return strings.Join(code, "\n\n") + "\n"
}

// renderQueryFile renders each query's declarations and then its procedure,
// written by the template named for its command, such as command_one.
func renderQueryFile(templates *template.Template, engine databaseEngine, queryFile odinQueryFile) mo.Result[string] {
	outcome := mo.Ok([]string{})
	for _, query := range queryFile.Queries {
		commandTemplate := commandTemplatePrefix + query.Command
		outcome = mo.Fold(outcome,
			func(parts []string) mo.Result[[]string] {
				return mo.Fold(mo.EmptyableToOption(templates.Lookup(commandTemplate)),
					func(*template.Template) mo.Result[[]string] { return mo.Ok(parts) },
					func(error) mo.Result[[]string] {
						return mo.Err[[]string](UnsupportedCommandError{Query: query.SQLName, Command: query.Command, Engine: engine.name, Supported: supportedCommands(templates)})
					})
			}, mo.Err[[]string])
		for _, name := range []string{"query_declarations", commandTemplate} {
			outcome = mo.Fold(outcome,
				func(parts []string) mo.Result[[]string] {
					return mo.Fold(renderTemplate(templates, name, query),
						func(part string) mo.Result[[]string] {
							return mo.Ok(append(parts, strings.Trim(part, "\n")))
						}, mo.Err[[]string])
				}, mo.Err[[]string])
		}
	}
	return mo.Fold(outcome,
		func(parts []string) mo.Result[string] { return mo.Ok(strings.Join(parts, "\n\n") + "\n") },
		mo.Err[string])
}

// commandTemplatePrefix starts the name of each template that renders one
// query command; the rest of the name is the command.
const commandTemplatePrefix = "command_"

// supportedCommands lists, sorted, the commands the engine's templates render.
func supportedCommands(templates *template.Template) []string {
	commands := []string{}
	for _, defined := range templates.Templates() {
		if command, isCommand := strings.CutPrefix(defined.Name(), commandTemplatePrefix); isCommand {
			commands = append(commands, command)
		}
	}
	slices.Sort(commands)
	return commands
}

// runtimeTemplateSuffix ends the name of each runtime fragment in an engine's
// runtime folders, rendered with the block's templates rather than treated as
// a standalone Odin source file.
const runtimeTemplateSuffix = ".odin.tmpl"

// ownerRuntimeFolder holds, under each engine's templates, the runtime
// declarations the package that owns a block's runtime writes once and
// exports, because they must be one copy for every block, such as the
// statements kept for each connection.
const ownerRuntimeFolder = "owner_runtime"

// blockRuntimeFolder holds, under each engine's templates, the pure helpers
// a block's statements call, such as the column readers, of which every
// block writes its own private copy.
const blockRuntimeFolder = "block_runtime"

// runtimePieces is every helper the block's runtime files may hold: the
// pieces of the engine's runtime folders the block writes, and a read and a
// write helper for each enum and each distinct column type.
func runtimePieces(templates *template.Template, engine databaseEngine, owner runtimeOwner, types blockTypes) mo.Result[[]runtimePiece] {
	outcome := mo.Ok([]runtimePiece{})
	for _, runtimeFolder := range owner.runtimeFolders() {
		outcome = mo.Fold(outcome,
			func(pieces []runtimePiece) mo.Result[[]runtimePiece] {
				return mo.Fold(folderRuntimePieces(templates, engine, runtimeFolder),
					func(folderPieces []runtimePiece) mo.Result[[]runtimePiece] {
						return mo.Ok(slices.Concat(pieces, folderPieces))
					}, mo.Err[[]runtimePiece])
			}, mo.Err[[]runtimePiece])
	}
	return mo.Fold(outcome,
		func(pieces []runtimePiece) mo.Result[[]runtimePiece] {
			return mo.Fold(enumRuntimePieces(templates, types.enums),
				func(enumPieces []runtimePiece) mo.Result[[]runtimePiece] {
					return mo.Fold(distinctRuntimePieces(templates, types.distinct),
						func(distinctPieces []runtimePiece) mo.Result[[]runtimePiece] {
							return mo.Ok(slices.Concat(pieces, enumPieces, distinctPieces))
						}, mo.Err[[]runtimePiece])
				}, mo.Err[[]runtimePiece])
		}, mo.Err[[]runtimePiece])
}

// distinctRuntimePieces is a read and a write helper for each distinct
// column type, each converting to and from the type it is declared over.
func distinctRuntimePieces(templates *template.Template, distinct distinctTypeSet) mo.Result[[]runtimePiece] {
	outcome := mo.Ok([]runtimePiece{})
	for _, declared := range distinct.ordered {
		for _, direction := range declared.helperTemplates() {
			outcome = mo.Fold(outcome,
				func(pieces []runtimePiece) mo.Result[[]runtimePiece] {
					return mo.Fold(renderTemplate(templates, direction, declared),
						func(code string) mo.Result[[]runtimePiece] {
							return mo.Ok(append(pieces, runtimePiece{name: direction + "_" + declared.QualifiedType(), code: code}))
						}, mo.Err[[]runtimePiece])
				}, mo.Err[[]runtimePiece])
		}
	}
	return outcome
}

// folderRuntimePieces is one per .odin.tmpl fragment in one of the engine's
// runtime folders, each rendered with the block's template functions.
func folderRuntimePieces(templates *template.Template, engine databaseEngine, runtimeFolder string) mo.Result[[]runtimePiece] {
	folder := "templates/" + engine.name + "/" + runtimeFolder
	return mo.Fold(mo.TupleToResult(fs.ReadDir(templateFiles, folder)),
		func(entries []fs.DirEntry) mo.Result[[]runtimePiece] {
			files := mo.Ok([]runtimePiece{})
			for _, entry := range entries {
				files = mo.Fold(files,
					func(pieces []runtimePiece) mo.Result[[]runtimePiece] {
						return mo.Fold(mo.TupleToResult(fs.ReadFile(templateFiles, path.Join(folder, entry.Name()))),
							func(code []byte) mo.Result[[]runtimePiece] {
								name := strings.TrimSuffix(entry.Name(), runtimeTemplateSuffix)
								return mo.Fold(renderRuntimeTemplate(templates, entry.Name(), string(code)),
									func(rendered string) mo.Result[[]runtimePiece] {
										return mo.Ok(append(pieces, runtimePiece{name: name, code: rendered}))
									}, mo.Err[[]runtimePiece])
							}, mo.Err[[]runtimePiece])
					}, mo.Err[[]runtimePiece])
			}
			return files
		}, mo.Err[[]runtimePiece])
}

// enumRuntimePieces is a read and a write helper for each enum.
func enumRuntimePieces(templates *template.Template, enums sqlEnums) mo.Result[[]runtimePiece] {
	outcome := mo.Ok([]runtimePiece{})
	for _, enum := range enums.ordered {
		for _, direction := range []string{"enum_read", "enum_write"} {
			outcome = mo.Fold(outcome,
				func(pieces []runtimePiece) mo.Result[[]runtimePiece] {
					return mo.Fold(renderTemplate(templates, direction, enum),
						func(code string) mo.Result[[]runtimePiece] {
							return mo.Ok(append(pieces, runtimePiece{name: direction + "_" + enum.TypeName, code: code}))
						}, mo.Err[[]runtimePiece])
				}, mo.Err[[]runtimePiece])
		}
	}
	return outcome
}

// renderRuntimeTemplate renders one runtime template with the
// block's template functions, parsed into a copy of the block's templates so
// the block's own set is left as it was.
func renderRuntimeTemplate(templates *template.Template, name string, code string) mo.Result[string] {
	return mo.Fold(mo.TupleToResult(templates.Clone()),
		func(copied *template.Template) mo.Result[string] {
			return mo.Fold(mo.TupleToResult(copied.New(name).Parse(code)),
				func(parsed *template.Template) mo.Result[string] { return renderTemplate(parsed, name, nil) },
				func(cause error) mo.Result[string] {
					return mo.Err[string](fmt.Errorf("parsing %s: %w", name, cause))
				})
		}, mo.Err[string])
}

// renderTemplate executes one named template.
func renderTemplate(templates *template.Template, name string, data any) mo.Result[string] {
	output := bytes.Buffer{}
	executeError := templates.ExecuteTemplate(&output, name, data)
	return mo.Fold(mo.TupleToResult(output.String(), executeError), mo.Ok[string],
		func(cause error) mo.Result[string] {
			return mo.Err[string](fmt.Errorf("rendering %s: %w", name, cause))
		})
}
