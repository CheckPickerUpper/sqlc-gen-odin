package generation

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path"
	"strings"

	"github.com/samber/mo"
	"github.com/sqlc-dev/plugin-sdk-go/plugin"
)

// pluginOptions is the `options` mapping of a codegen entry in sqlc.yaml.
type pluginOptions struct {
	// Package is the Odin package name of the generated files. It defaults to
	// the last element of the codegen `out` folder.
	Package string `json:"package"`
	// PackagePerFile puts each SQLite query file in its own package.
	PackagePerFile bool `json:"package_per_file"`
	// BindingImport is the import path of the libpq or sqlite3 binding package
	// the user's project supplies, such as "shared:odin-postgresql".
	BindingImport string `json:"binding_import"`
	// ColumnTypes declares an Odin type for each table.column: one of the
	// plugin's own types, as a string, or a project's distinct type with the
	// import path of its package, as an object.
	ColumnTypes map[string]columnTypeOption `json:"column_types"`
	// EnumColumns declares, for each table.column of a text column, a
	// project's Odin enum the column holds as one of its members' names, with
	// the import path of its package, as an object.
	EnumColumns map[string]distinctTypeDeclaration `json:"enum_columns"`
	// ErrorCodes gives each failure the generated outcomes can hold its
	// permanent error code, such as "AB-1001", for a project that enforces
	// permanent error-code attributes on its outcomes. When it is set, every
	// failure is written with `@(error_code = "...")` and every other outcome
	// member with `@(not_an_error)`, and the project compiles with
	// `-custom-attribute:error_code,not_an_error`.
	ErrorCodes map[string]string `json:"error_codes"`
	// ErrorMessages gives each failure ErrorCodes gives a code its message
	// template for users, written as the `@message` line that ends the
	// failure's comment. A block that sets one of ErrorCodes and ErrorMessages
	// sets both, for the same failures.
	ErrorMessages map[string]string `json:"error_messages"`
	// QueryNameType is the distinct type a Query_Error holds the failed
	// query's name as, such as kinds.Query_Name, with the import path of
	// its package, for a project that prints only text of types it declared.
	// When it is not set, the name is a string.
	QueryNameType mo.Option[distinctTypeDeclaration] `json:"query_name_type"`
	// RuntimeImport is the Odin import path of another block's generated
	// package, such as "../../queries". When it is set, the block writes no
	// query_outcomes.odin and no runtime file, and names every outcome type
	// and runtime helper through that package, imported by its last path
	// element.
	RuntimeImport string `json:"runtime_import"`
	// RuntimeUsesErrorCodes says, on a block with RuntimeImport, whether the
	// imported package's block sets error_codes. When it is true, each row
	// type this block declares is written with `@(not_an_error)`, so a
	// project that checks custom error-code attributes accepts the block's
	// result unions. sqlc runs each block alone, so this block cannot read the
	// imported block's options, and this is the one place that fact is given.
	RuntimeUsesErrorCodes mo.Option[bool] `json:"runtime_uses_error_codes"`
	// InterruptedReads chooses what a SQLite :one or :many query does when it
	// fails after it began reading: "return_rows", the default, returns what
	// it read in a Reading_Interrupted member of its outcome, and
	// "count_rows" frees it and returns a Query_Error whose failure is
	// Read_Stopped. A block with RuntimeImport sets the value the imported
	// package's block sets, because sqlc runs each block alone.
	InterruptedReads mo.Option[interruptedReadsSetting] `json:"interrupted_reads"`
}

// MissingOptionError is a required plugin option that sqlc.yaml does not set.
type MissingOptionError struct {
	Option  string
	Example string
}

// Error names the option and shows a value it could take.
func (missing MissingOptionError) Error() string {
	return fmt.Sprintf("plugin option %q is required, such as %s", missing.Option, missing.Example)
}

// readPluginOptions decodes the plugin options, refusing unknown keys, a
// missing binding import, an interrupted_reads value that names no
// behaviour, runtime_import beside error_codes or error_messages, and
// runtime_uses_error_codes without runtime_import.
func readPluginOptions(request *plugin.GenerateRequest, keywords odinKeywords) mo.Result[pluginOptions] {
	options := pluginOptions{Package: path.Base(request.GetSettings().GetCodegen().GetOut()), PackagePerFile: false, BindingImport: "", ColumnTypes: map[string]columnTypeOption{}, EnumColumns: map[string]distinctTypeDeclaration{}, ErrorCodes: map[string]string{}, ErrorMessages: map[string]string{}, QueryNameType: mo.None[distinctTypeDeclaration](), RuntimeImport: "", RuntimeUsesErrorCodes: mo.None[bool](), InterruptedReads: mo.None[interruptedReadsSetting]()}
	decoded := mo.Ok(options)
	if len(request.GetPluginOptions()) > 0 {
		decoder := json.NewDecoder(bytes.NewReader(request.GetPluginOptions()))
		decoder.DisallowUnknownFields()
		decodeError := decoder.Decode(&options)
		decoded = mo.TupleToResult(options, decodeError)
	}
	return mo.Fold(decoded,
		func(decodedOptions pluginOptions) mo.Result[pluginOptions] {
			if decodedOptions.BindingImport == "" {
				return mo.Err[pluginOptions](MissingOptionError{Option: "binding_import", Example: `"shared:odin-postgresql" or "shared:sqlite3"`})
			}
			failureOptions := decodedOptions.failureOptionsSet()
			if decodedOptions.RuntimeImport != "" && len(failureOptions) > 0 {
				return mo.Err[pluginOptions](RuntimeImportWithFailureOptionsError{RuntimeImport: decodedOptions.RuntimeImport, Options: failureOptions})
			}
			if decodedOptions.RuntimeImport == "" {
				return mo.Fold(decodedOptions.RuntimeUsesErrorCodes,
					func(runtimeUsesErrorCodes bool) mo.Result[pluginOptions] {
						return mo.Err[pluginOptions](RuntimeUsesErrorCodesWithoutRuntimeImportError{Package: decodedOptions.Package, RuntimeUsesErrorCodes: runtimeUsesErrorCodes})
					},
					func(error) mo.Result[pluginOptions] {
						return mo.TupleToResult(decodedOptions, keywords.checkIdentifier("package option", decodedOptions.Package))
					})
			}
			return mo.TupleToResult(decodedOptions, keywords.checkIdentifier("package option", decodedOptions.Package))
		},
		func(decodeError error) mo.Result[pluginOptions] {
			return mo.Err[pluginOptions](fmt.Errorf("plugin options: %w", decodeError))
		})
}

// failureOptionsSet names each option the block sets that shapes the
// failures its query_outcomes.odin declares: error_codes, error_messages and
// query_name_type, in that order.
func (options pluginOptions) failureOptionsSet() []string {
	set := []string{}
	if len(options.ErrorCodes) > 0 {
		set = append(set, "error_codes")
	}
	if len(options.ErrorMessages) > 0 {
		set = append(set, "error_messages")
	}
	return mo.Fold(options.QueryNameType,
		func(distinctTypeDeclaration) []string { return append(set, "query_name_type") },
		func(error) []string { return set })
}

// RuntimeImportWithFailureOptionsError is a block that sets runtime_import
// beside an option that shapes the failures query_outcomes.odin declares:
// error_codes, error_messages or query_name_type. Such a block declares no
// failure of its own: its failures are the imported package's, so those
// options belong on that package's block.
type RuntimeImportWithFailureOptionsError struct {
	RuntimeImport string
	// Options is each failure option the block sets.
	Options []string
}

// Error names runtime_import, the failure options set beside it and the
// block they belong on.
func (conflict RuntimeImportWithFailureOptionsError) Error() string {
	quoted := []string{}
	for _, option := range conflict.Options {
		quoted = append(quoted, fmt.Sprintf("%q", option))
	}
	return fmt.Sprintf("plugin option \"runtime_import\" cannot be set beside %s: this block declares no failure of its own, so set them on the block that generates %q, and set \"runtime_uses_error_codes\" to true here when that block sets \"error_codes\"", strings.Join(quoted, " and "), conflict.RuntimeImport)
}

// RuntimeUsesErrorCodesWithoutRuntimeImportError is a block that sets
// runtime_uses_error_codes and imports no other block's runtime, so the
// option describes nothing.
type RuntimeUsesErrorCodesWithoutRuntimeImportError struct {
	Package               string
	RuntimeUsesErrorCodes bool
}

// Error names the option, its value, the package and the option it needs.
func (alone RuntimeUsesErrorCodesWithoutRuntimeImportError) Error() string {
	return fmt.Sprintf("plugin option \"runtime_uses_error_codes\" is %t on package %s, which sets no \"runtime_import\"; it says whether an imported runtime uses error codes, so set it only beside runtime_import", alone.RuntimeUsesErrorCodes, alone.Package)
}
