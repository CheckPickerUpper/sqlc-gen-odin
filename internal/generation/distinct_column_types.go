package generation

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"

	"github.com/CheckPickerUpper/outcome"
	"github.com/samber/mo"
	"github.com/sqlc-dev/plugin-sdk-go/plugin"

	"github.com/CheckPickerUpper/sqlc-gen-odin/internal/typemapping"
)

// columnTypeOption is one column_types value as sqlc.yaml writes it: a
// string naming one of the plugin's own Odin types, or an object naming a
// project's distinct type and the import path of its package.
type columnTypeOption struct {
	declaration columnTypeDeclaration
}

// columnTypeDeclaration is what a column_types value declares.
//
//sumtype:decl
type columnTypeDeclaration interface {
	isColumnTypeDeclaration()
}

// pluginColumnType is one of the plugin's own Odin types, such as [384]f32
// or a type the type table maps a SQL type to.
type pluginColumnType struct {
	odinType string
}

// distinctTypeDeclaration is a project's distinct Odin type, such as
// kinds.Hex_Digest, and the import path of the package declaring it.
type distinctTypeDeclaration struct {
	qualifiedType string
	importPath    string
}

// memberNameDeclaration is a project's Odin enum that a text column holds
// as one of its members' names, declared by an enum_columns entry.
type memberNameDeclaration struct {
	enum distinctTypeDeclaration
}

func (pluginColumnType) isColumnTypeDeclaration()        {}
func (distinctTypeDeclaration) isColumnTypeDeclaration() {}
func (memberNameDeclaration) isColumnTypeDeclaration()   {}

// distinctTypeObject is the object form of a distinct type declaration as
// JSON spells it.
type distinctTypeObject struct {
	Type   string `json:"type"`
	Import string `json:"import"`
}

// UnmarshalJSON reads a distinct type declaration: an object holding only
// "type" and "import".
func (declaration *distinctTypeDeclaration) UnmarshalJSON(encoded []byte) error {
	object := distinctTypeObject{Type: "", Import: ""}
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.DisallowUnknownFields()
	decodeError := decoder.Decode(&object)
	*declaration = distinctTypeDeclaration{qualifiedType: object.Type, importPath: object.Import}
	return decodeError
}

// NullColumnTypeError is a column_types value written as null.
type NullColumnTypeError struct{}

// Error says what the value may be instead.
func (NullColumnTypeError) Error() string {
	return "a column_types value is an Odin type as a string, or an object with \"type\" and \"import\", not null"
}

// UnmarshalJSON reads a column_types value: a string, or an object holding
// only "type" and "import".
func (option *columnTypeOption) UnmarshalJSON(encoded []byte) error {
	trimmed := bytes.TrimSpace(encoded)
	if bytes.Equal(trimmed, []byte("null")) {
		return NullColumnTypeError{}
	}
	if bytes.HasPrefix(trimmed, []byte(`"`)) {
		odinType := ""
		decodeError := json.Unmarshal(trimmed, &odinType)
		*option = columnTypeOption{declaration: pluginColumnType{odinType: odinType}}
		return decodeError
	}
	declared := distinctTypeDeclaration{qualifiedType: "", importPath: ""}
	decodeError := declared.UnmarshalJSON(trimmed)
	*option = columnTypeOption{declaration: declared}
	return decodeError
}

// distinctColumnType is a project's distinct Odin type a column is read and
// written as, over the Odin type the column's SQL type maps to, which the
// generated helpers convert to and from.
type distinctColumnType struct {
	// column is the first column_types entry that declares the type.
	column         string
	name           distinctTypeName
	representation typemapping.Mapping
	storage        columnStorage
}

// QualifiedType is the type as the generated code names it, such as kinds.Hex_Digest.
func (distinct distinctColumnType) QualifiedType() string {
	return distinct.name.QualifiedType()
}

// ReadHelper is the generated procedure that reads a column as the type.
func (distinct distinctColumnType) ReadHelper() string {
	return "read_" + snakeCase(distinct.name.packageImport.alias) + "_" + snakeCase(distinct.name.typeName)
}

// WriteHelper is the generated procedure that writes a parameter of the type.
func (distinct distinctColumnType) WriteHelper() string {
	return "write_" + snakeCase(distinct.name.packageImport.alias) + "_" + snakeCase(distinct.name.typeName)
}

// Representation is the mapping of the column's SQL type: the Odin type the
// distinct type is declared over and its read and write helpers.
func (distinct distinctColumnType) Representation() typemapping.Mapping {
	return distinct.representation
}

// sqlType is the type the generated fields hold and the helpers that convert
// it. An enum held by its members' names is a value the read copies nothing
// for, so its field is in the form its own helpers read and write.
func (distinct distinctColumnType) sqlType() sqlTypeInOdin {
	form := valueForm(distinctForm{representation: distinct.representation.OdinType})
	switch distinct.storage.(type) {
	case storedAsRepresentation:
	case storedAsMemberName:
		form = helperForm{}
	case nil:
	}
	return sqlTypeInOdin{
		valueType: distinct.QualifiedType(), readHelper: mo.Some(distinct.ReadHelper()), writeHelper: distinct.WriteHelper(),
		form: form,
	}
}

// qualifiedTypePattern is a package alias and a type name, such as kinds.Hex_Digest.
var qualifiedTypePattern = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)\.([A-Za-z_][A-Za-z0-9_]*)$`)

// QualifiedTypeError is a distinct column type that is not a package alias
// and a type name.
type QualifiedTypeError struct {
	Type string
}

// Error names the type and the shape it must have.
func (unqualified QualifiedTypeError) Error() string {
	return fmt.Sprintf("distinct type %q is not a package alias and a type name, such as kinds.Hex_Digest", unqualified.Type)
}

// MissingImportError is a distinct column type with no import path for its package.
type MissingImportError struct {
	Type string
}

// Error names the type and the field it lacks.
func (missing MissingImportError) Error() string {
	return fmt.Sprintf("distinct type %s gives no \"import\", the path of the package that declares it", missing.Type)
}

// DistinctTypeAliasError is a distinct column type whose qualifier, the name
// the generated code imports its package as, cannot be that name.
type DistinctTypeAliasError struct {
	Type    string
	Alias   string
	Refusal RuntimeImportAliasRefusal
}

// Error names the type, the alias and why the alias cannot be used.
func (refused DistinctTypeAliasError) Error() string {
	return fmt.Sprintf("distinct type %s would import its package as %s, %s", refused.Type, refused.Alias, refused.Refusal.reason())
}

// distinctTypeName is a distinct type the generated code names: the package
// declaring it, imported by the type's qualifier, and the type's own name.
type distinctTypeName struct {
	packageImport odinImport
	typeName      string
}

// QualifiedType is the type as the generated code names it, such as kinds.Hex_Digest.
func (name distinctTypeName) QualifiedType() string {
	return name.packageImport.alias + "." + name.typeName
}

// readDistinctTypeName reads a distinct declaration's qualifier, type name
// and import, refusing a type that is not a qualifier and a name, a
// qualifier that is an Odin keyword, and a declaration with no import.
func readDistinctTypeName(declared distinctTypeDeclaration, keywords odinKeywords) mo.Result[distinctTypeName] {
	parts := qualifiedTypePattern.FindStringSubmatch(declared.qualifiedType)
	if len(parts) != 3 {
		return mo.Err[distinctTypeName](QualifiedTypeError{Type: declared.qualifiedType})
	}
	alias, typeName := parts[1], parts[2]
	if slices.Contains(keywords.words, alias) {
		return mo.Err[distinctTypeName](DistinctTypeAliasError{Type: declared.qualifiedType, Alias: alias, Refusal: AliasIsKeyword{}})
	}
	if declared.importPath == "" {
		return mo.Err[distinctTypeName](MissingImportError{Type: declared.qualifiedType})
	}
	return mo.Ok(distinctTypeName{packageImport: odinImport{alias: alias, path: declared.importPath}, typeName: typeName})
}

// resolveDistinctType reads a distinct declaration: its qualifier and type
// name, its import, and the mapping of the column's SQL type it is declared over.
func resolveDistinctType(name string, declared distinctTypeDeclaration, column *plugin.Column, engine databaseEngine, types typemapping.Table, keywords odinKeywords, storage columnStorage) outcome.Result[distinctColumnType] {
	return outcome.Fold(outcome.TupleToResult(readDistinctTypeName(declared, keywords).Get()),
		func(typeName distinctTypeName) outcome.Result[distinctColumnType] {
			return outcome.Fold(outcome.TupleToResult(types.Lookup(engine.name, engine.typeKey(column.GetType())).Get()),
				func(representation typemapping.Mapping) outcome.Result[distinctColumnType] {
					return outcome.Ok(distinctColumnType{column: name, name: typeName, representation: representation, storage: storage})
				}, outcome.Err[distinctColumnType])
		}, outcome.Err[distinctColumnType])
}

// ImportPathsDisagreeError is two column_types entries whose distinct types
// share a qualifier and name two import paths for it.
type ImportPathsDisagreeError struct {
	Alias        string
	FirstColumn  string
	FirstPath    string
	SecondColumn string
	SecondPath   string
}

// Error names the qualifier and each entry with its path.
func (disagree ImportPathsDisagreeError) Error() string {
	return fmt.Sprintf("column_types entries %q and %q import %s from two paths, %q and %q; give one package one path", disagree.FirstColumn, disagree.SecondColumn, disagree.Alias, disagree.FirstPath, disagree.SecondPath)
}

// DistinctTypeRepresentationsError is one distinct type declared on columns
// whose SQL types map to two Odin types, which one distinct type cannot be
// declared over.
type DistinctTypeRepresentationsError struct {
	Type                 string
	FirstColumn          string
	FirstRepresentation  string
	SecondColumn         string
	SecondRepresentation string
}

// Error names the type and each entry with the Odin type its column maps to.
func (disagree DistinctTypeRepresentationsError) Error() string {
	return fmt.Sprintf("column_types entries %q and %q declare %s over %s and %s; a distinct type is declared over one type", disagree.FirstColumn, disagree.SecondColumn, disagree.Type, disagree.FirstRepresentation, disagree.SecondRepresentation)
}

// distinctTypeSet is every distinct column type of a block, one per qualified
// type, in the order their first entries sort.
type distinctTypeSet struct {
	ordered []distinctColumnType
}

// with is the set holding one more declared column's distinct type, refusing
// a qualifier that names a second import path and a type over a second
// representation.
func (set distinctTypeSet) with(added distinctColumnType) outcome.Result[distinctTypeSet] {
	for _, held := range set.ordered {
		heldImport, addedImport := held.name.packageImport, added.name.packageImport
		if heldImport.alias == addedImport.alias && heldImport.path != addedImport.path {
			return outcome.Err[distinctTypeSet](ImportPathsDisagreeError{Alias: addedImport.alias, FirstColumn: held.column, FirstPath: heldImport.path, SecondColumn: added.column, SecondPath: addedImport.path})
		}
		if held.QualifiedType() != added.QualifiedType() {
			continue
		}
		if held.storage != added.storage {
			return outcome.Err[distinctTypeSet](DistinctTypeStoragesError{Type: added.QualifiedType(), FirstColumn: held.column, SecondColumn: added.column})
		}
		if held.representation.OdinType != added.representation.OdinType {
			return outcome.Err[distinctTypeSet](DistinctTypeRepresentationsError{Type: added.QualifiedType(), FirstColumn: held.column, FirstRepresentation: held.representation.OdinType, SecondColumn: added.column, SecondRepresentation: added.representation.OdinType})
		}
		return outcome.Ok(set)
	}
	return outcome.Ok(distinctTypeSet{ordered: append(slices.Clone(set.ordered), added)})
}

// imports is one import per qualifier the set's types use.
func (set distinctTypeSet) imports() []odinImport {
	imports := []odinImport{}
	for _, distinct := range set.ordered {
		if !slices.Contains(imports, distinct.name.packageImport) {
			imports = append(imports, distinct.name.packageImport)
		}
	}
	return imports
}

// checkAliasesFree refuses a distinct type whose qualifier is the name the
// generated code already imports another package as.
func (set distinctTypeSet) checkAliasesFree(takenAliases []string) error {
	for _, distinct := range set.ordered {
		if slices.Contains(takenAliases, distinct.name.packageImport.alias) {
			return ColumnTypeDeclarationError{Column: distinct.column, Cause: DistinctTypeAliasError{Type: distinct.QualifiedType(), Alias: distinct.name.packageImport.alias, Refusal: AliasAlreadyImported{}}}
		}
	}
	return nil
}
