package generation

import (
	"fmt"

	"github.com/samber/mo"
	"github.com/sqlc-dev/plugin-sdk-go/plugin"
)

// odinEnum is a SQL enum as the Odin enum the generated code declares.
type odinEnum struct {
	// TypeName is the Odin enum's name, such as Mood.
	TypeName string
	// TextTableName is the constant that holds each member's SQL text, such as MOOD_TEXT.
	TextTableName string
	// ReadHelper and WriteHelper are the generated procedures that read a
	// column of this enum and write a parameter of it.
	ReadHelper  string
	WriteHelper string
	Members     []odinEnumMember
}

// odinEnumMember is one value of a SQL enum: its Odin member name and its SQL text.
type odinEnumMember struct {
	Name string
	Text string
}

// sqlEnumKey identifies a SQL enum by schema and name, with the default schema written out.
type sqlEnumKey struct {
	schema string
	name   string
}

// DuplicateEnumMemberError is two values of one SQL enum that become the same Odin member name.
type DuplicateEnumMemberError struct {
	Enum       string
	MemberName string
	FirstText  string
	SecondText string
}

// Error names the enum, the clashing Odin member and the two SQL values.
func (duplicate DuplicateEnumMemberError) Error() string {
	return fmt.Sprintf("enum %q: values %q and %q both become Odin member %s", duplicate.Enum, duplicate.FirstText, duplicate.SecondText, duplicate.MemberName)
}

// EmptyEnumError is a SQL enum with no values, which no Odin value can hold.
type EmptyEnumError struct {
	Enum string
}

// Error names the empty enum.
func (empty EmptyEnumError) Error() string {
	return fmt.Sprintf("enum %q has no values, so no Odin value can hold it; give it a value", empty.Enum)
}

// sqlEnums is every enum in the catalog, indexed by schema and name.
type sqlEnums struct {
	defaultSchema string
	ordered       []odinEnum
	index         map[sqlEnumKey]odinEnum
}

// readEnums turns every enum of the catalog into an Odin enum. An enum
// outside the default schema is named with its schema, so other.mood is Other_Mood.
func readEnums(catalog *plugin.Catalog, keywords odinKeywords) mo.Result[sqlEnums] {
	outcome := mo.Ok(sqlEnums{defaultSchema: catalog.GetDefaultSchema(), ordered: []odinEnum{}, index: map[sqlEnumKey]odinEnum{}})
	for _, schema := range catalog.GetSchemas() {
		for _, enum := range schema.GetEnums() {
			outcome = mo.Fold(outcome,
				func(enums sqlEnums) mo.Result[sqlEnums] {
					qualifiedName := enum.GetName()
					if schema.GetName() != enums.defaultSchema {
						qualifiedName = schema.GetName() + "_" + enum.GetName()
					}
					return mo.Fold(buildEnum(qualifiedName, enum, keywords),
						func(generated odinEnum) mo.Result[sqlEnums] {
							enums.ordered = append(enums.ordered, generated)
							enums.index[sqlEnumKey{schema: schema.GetName(), name: enum.GetName()}] = generated
							return mo.Ok(enums)
						}, mo.Err[sqlEnums])
				}, mo.Err[sqlEnums])
		}
	}
	return outcome
}

// buildEnum names an enum's type, its text table, its helpers and its members.
func buildEnum(qualifiedName string, enum *plugin.Enum, keywords odinKeywords) mo.Result[odinEnum] {
	typeName := adaCase(qualifiedName)
	return mo.Fold(mo.TupleToResult(typeName, keywords.checkIdentifier("enum", typeName)),
		func(checkedName string) mo.Result[odinEnum] {
			return mo.Fold(buildEnumMembers(enum, keywords),
				func(members []odinEnumMember) mo.Result[odinEnum] {
					return mo.Ok(odinEnum{
						TypeName:      checkedName,
						TextTableName: screamingCase(qualifiedName) + "_TEXT",
						ReadHelper:    "read_" + snakeCase(qualifiedName),
						WriteHelper:   "write_" + snakeCase(qualifiedName),
						Members:       members,
					})
				}, mo.Err[odinEnum])
		}, mo.Err[odinEnum])
}

// buildEnumMembers checks each member's name and refuses a name used twice.
func buildEnumMembers(enum *plugin.Enum, keywords odinKeywords) mo.Result[[]odinEnumMember] {
	if len(enum.GetVals()) == 0 {
		return mo.Err[[]odinEnumMember](EmptyEnumError{Enum: enum.GetName()})
	}
	outcome := mo.Ok([]odinEnumMember{})
	textByMember := map[string]string{}
	for _, value := range enum.GetVals() {
		outcome = mo.Fold(outcome,
			func(members []odinEnumMember) mo.Result[[]odinEnumMember] {
				memberName := adaCase(value)
				return mo.Fold(mo.TupleToResult(memberName, keywords.checkIdentifier(fmt.Sprintf("value %q of enum %q becomes", value, enum.GetName()), memberName)),
					func(checkedName string) mo.Result[[]odinEnumMember] {
						if firstText, taken := textByMember[checkedName]; taken {
							return mo.Err[[]odinEnumMember](DuplicateEnumMemberError{Enum: enum.GetName(), MemberName: checkedName, FirstText: firstText, SecondText: value})
						}
						textByMember[checkedName] = value
						return mo.Ok(append(members, odinEnumMember{Name: checkedName, Text: value}))
					}, mo.Err[[]odinEnumMember])
			}, mo.Err[[]odinEnumMember])
	}
	return outcome
}

// find returns the enum a column type names. sqlc leaves the schema empty
// for a type in the default schema.
func (enums sqlEnums) find(identifier *plugin.Identifier) mo.Option[odinEnum] {
	schema := identifier.GetSchema()
	if schema == "" {
		schema = enums.defaultSchema
	}
	enum, found := enums.index[sqlEnumKey{schema: schema, name: identifier.GetName()}]
	return mo.TupleToOption(enum, found)
}

// UnsupportedEnumError is an enum in the catalog of an engine whose SQL has
// no enum type, which sqlc never reports for it and the plugin has no Odin for.
type UnsupportedEnumError struct {
	Engine string
	Enum   string
}

// Error names the engine and the enum.
func (unsupported UnsupportedEnumError) Error() string {
	return fmt.Sprintf("enum %q: the %s engine has no enum type, so sqlc-gen-odin writes no Odin for one", unsupported.Enum, unsupported.Engine)
}

// readEngineEnums reads the catalog's enums for an engine whose SQL has an
// enum type, and refuses, naming the first one, a catalog that carries an
// enum for an engine whose SQL has none.
func readEngineEnums(catalog *plugin.Catalog, engine databaseEngine, keywords odinKeywords) mo.Result[sqlEnums] {
	switch engine.enumType.(type) {
	case noSQLEnumType:
		for _, schema := range catalog.GetSchemas() {
			if enums := schema.GetEnums(); len(enums) > 0 {
				return mo.Err[sqlEnums](UnsupportedEnumError{Engine: engine.name, Enum: enums[0].GetName()})
			}
		}
	case sqlEnumType:
	case nil:
	}
	return readEnums(catalog, keywords)
}
