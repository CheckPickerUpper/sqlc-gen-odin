# sqlc-gen-odin

A [sqlc](https://sqlc.dev) plugin that generates type-safe Odin code from SQL.

sqlc reads your schema and queries, checks each query against the schema, and resolves the type of every parameter and result column. This plugin turns those checked queries into Odin: one procedure per query and one struct per row.

## What the generated code guarantees

- A query that names a missing table or column, or passes the wrong number of arguments, fails when you run `sqlc generate`, not at run time.
- Parameters and result columns carry exact Odin types, with `Maybe(T)` for nullable columns.
- Unmapped SQL types stop `sqlc generate` with an error naming the query, the column and the type; the plugin never emits `string` or `rawptr` fallbacks.
- Each query returns a named `union #no_nil` of its result and `Query_Error`, never a `(T, bool)` pair or nil.
- Generated procedures carry `@(require_results)`, so the compiler refuses a call whose result is ignored.
- Row and parameter structs are `#all_or_none`, so a literal that leaves out a field does not compile.
- The generated code passes `odin check` with `-vet -strict-style -vet-cast -vet-using-param -vet-unused-procedures -disallow-do -warnings-as-errors`.

## Usage

Build the plugin to WebAssembly (see [CONTRIBUTING.md](CONTRIBUTING.md)) and name it in `sqlc.yaml`:

```yaml
version: "2"
plugins:
  - name: odin
    wasm:
      url: file://path/to/sqlc-gen-odin.wasm
      sha256: <sha256 of the file>
sql:
  - engine: postgresql
    schema: schema.sql
    queries: query.sql
    codegen:
      - out: queries
        plugin: odin
        options:
          package: queries
          binding_import: "shared:odin-postgresql"
```

Then run `sqlc generate`.

| Option | Required | Meaning |
|---|---|---|
| `binding_import` | yes | The import path of the binding package your project supplies: [laytan/odin-postgresql](https://github.com/laytan/odin-postgresql) for `postgresql`, and for `sqlite` a package that binds the calls listed under "The SQLite binding" below. Odin has no package registry, so the generated code imports whichever copy your project keeps. |
| `package` | no | The Odin package name of the generated files. It defaults to the last folder of `out`. |
| `package_per_file` | no | For `sqlite`, put each SQL file in its own Odin package while sharing one runtime. Defaults to `false`. Setting it on `postgresql` is an error. |
| `column_types` | no | A map from `<table>.<column>` to an Odin type: a fixed-length float32 vector such as `[384]f32`, a type from the type table below, or an object declaring a [distinct column type](#a-projects-own-distinct-type). |
| `enum_columns` | no | For `sqlite`, a map from `<table>.<column>` on a text column to an object declaring a project's Odin enum stored by its members' names. Setting it on `postgresql` is an error. See [A project's own enum, held by its members' names](#a-projects-own-enum-held-by-its-members-names). |
| `query_name_type` | no | The distinct type the generated `Query_Error` holds the failed query's name as, written like a [distinct column type](#a-projects-own-distinct-type): an object with `type`, such as `kinds.Query_Name`, and `import`, the path of the package that declares it, such as `"../kinds"`. The type is declared over `string`. Without it, `query_name` is a `string`. See [Failures](#failures). |
| `runtime_import` | no | The import path of another block's generated package, such as `"shared:queries/library"`, for a `sqlite` block that uses that package's outcome types and connection runtime instead of generating its own. See [One runtime for several blocks](#one-runtime-for-several-blocks). |
| `runtime_uses_error_codes` | no | On a block with `runtime_import`, `true` when the block that generates the imported package sets `error_codes`. See [One runtime for several blocks](#one-runtime-for-several-blocks). |
| `interrupted_reads` | no | What a `sqlite` `:one` or `:many` query returns when it fails after it began reading its result: `return_rows`, the default, returns what it read in a `Reading_Interrupted` member of its outcome, and `count_rows` frees what it read and returns a `Query_Error` whose failure is `Read_Stopped`. Any other value, or the option on a `postgresql` block, is an error. See [Failures](#failures). |
| `error_codes` | no | A map from each failure under "Failures" below, `Query_Error` included, to its permanent error code, such as `AB-1001`, for a project that enforces permanent error codes on its outcomes. Each failure is then written with `@(error_code = "...")`, and each success member and each member of a union a failure holds, such as the step a `Sqlite_Error` names (`Preparing_Statement`, `Binding_Parameter`, `Stepping_Statement`), with `@(not_an_error)`, so the project compiles with `-custom-attribute:error_code,not_an_error`. A block that sets `error_codes` sets `error_messages` for the same failures. A failure left without a code, or a name that is no failure of the engine, is an error. |
| `error_messages` | no | A map from each failure `error_codes` gives a code to its user-facing message template, such as `"The query returned {received, plural, one {# column} other {# columns}}."`. Each failure's comment then ends with `// @message <the message>`. A failure with a code and no message, a message on a block with no codes, a name that is no failure of the engine, and a message holding a line break are each an error naming the option. See [Failures](#failures). |

An unknown option stops `sqlc generate` with an error.

### The SQLite binding

The generated SQLite code imports the binding package as `sqlite3` and calls SQLite's C symbols without the `sqlite3_` prefix. The binding package must declare:

- `Connection` and `Statement`, opaque structs held by pointer.
- `Result_Code`, an enum covering SQLite's result codes, including `Ok`, `Row` and `Done`.
- `Storage_Class`, an enum with `Integer`, `Float`, `Text`, `Blob` and `Null`, returned by `column_type`.
- `Destructor`, a type with a `behaviour` field accepting `.Static` and `.Transient`.
- `PREPARE_PERSISTENT`, the constant for `SQLITE_PREPARE_PERSISTENT`.
- `prepare_v2` and `prepare_v3`, taking a `^Maybe(^Statement)` output parameter because SQLite leaves it `nil` when it compiles no statement, plus `step`, `reset`, `clear_bindings`, `finalize`, `close_v2`, `errmsg`, `extended_errcode`, `changes64`, `column_count` and `column_type`.
- The `column_*` readers your queries use: `column_int64` for integers and booleans, `column_double` for floats, `column_text` and `column_bytes` for text, and `column_blob` and `column_bytes` for blobs.
- The `bind_*` writers your queries use: `bind_int64` for integers and booleans, `bind_double` for floats, `bind_text` and `bind_text64` for text, `bind_blob64` and `bind_zeroblob` for blobs and `[N]f32` vectors, and `bind_null` for nullable parameters.

A statement is prepared once per connection and SQL text, with `SQLITE_PREPARE_PERSISTENT`, and kept: each later run of that query on that connection resets it, clears its parameters and runs it again. A query run again while its kept statement is running, as from a function SQLite calls while stepping it, gets a statement of its own for that run. Close a connection with the generated `close_connection`, which finalizes the connection's kept statements and then calls `sqlite3_close_v2`; a statement still running then is finalized when its run ends, and SQLite closes the connection with it.

### Column declarations

When sqlc's reported SQL type loses information a binding needs, declare the
column's Odin type in the plugin options. For sqlite-vec:

```yaml
options:
  binding_import: "shared:sqlite3"
  column_types:
    passage_vec.embedding: "[384]f32"
```

The key matches sqlc's source table and original column names literally
(case-sensitive). A result alias or a `sqlc.arg` name does not change it.
Schema qualifiers and wildcards are not supported; the same table and column
names in different schemas share a key.

The declaration takes precedence over SQL-type and enum mappings for every
parameter and result column from that source column. Nullability stays as sqlc
reports it: a nullable vector is `Maybe([384]f32)`. Arrays, `sqlc.slice` and
`sqlc.embed` remain unsupported.

An entry that matches no query parameter or result column is refused by name,
even when its column exists in the schema. An Odin
type with no helper pair for the engine, or with conflicting helper pairs in
the type table, is also refused; a refused declaration never uses the SQL-type
mapping instead.

`[N]f32`, for a positive whole `N`, is a float32 vector of `N` dimensions. A
parameter of that column is an Odin `[N]f32`, so a vector of another length is
another type and does not compile, and `write_f32_vector` binds it as the blob
sqlite-vec reads: the values in order, each as four little-endian bytes, on a
machine of either byte order. The generated code writes and matches such a
vector and does not read one back: a query that selects the column as a result
is refused by name. PostgreSQL has no vector form here, so an `[N]f32`
declaration on that engine is refused.

`[]u8` uses the existing `read_bytes` and `write_bytes` blob helpers, and the
caller packs the bytes itself.

sqlc sends neither the virtual-table module nor the vector dimension, so the
plugin cannot detect an omitted declaration, and cannot check that `N` is the
dimension the schema declares. A consumer that requires either refusal checks
its schema and declarations in its generate step.

#### A project's own distinct type

A column can be read and written as a distinct type the project declares, such
as `Hex_Digest :: distinct string` for a SHA-256. The value is an object naming
the type, qualified by the name the generated code imports its package as, and
the package's import path:

```yaml
options:
  binding_import: "shared:sqlite3"
  column_types:
    documents.digest:
      type: kinds.Hex_Digest
      import: "../kinds"
```

The row field and the parameter are `kinds.Hex_Digest`, or
`Maybe(kinds.Hex_Digest)` for a nullable column. The distinct type
is declared over the Odin type the column's SQL type maps to in the type table,
`string` for a text column. The block writes one private read and one private
write helper per distinct type, such as `read_kinds_hex_digest`,
which convert to and from that type through its own helpers, and
`destroy_result` frees a text or blob value of a distinct type like any other.
The generated files import the package under the qualifier, and only the files
that name it.

Generation refuses an entry by name when any of these holds:

- `type` is not a package qualifier and a type name.
- The object has a key other than `type` and `import`, or omits `import`.
- The qualifier is an Odin keyword or a name the generated code uses for another import.
- Two entries import the same qualifier from different paths.
- One distinct type is declared on columns whose SQL types map to different Odin types.

#### A project's own enum, held by its members' names

On SQLite, a text column can hold one of a project's Odin enums as the name of
a member, as `reflect.enum_string` spells it. `enum_columns` declares it, with
the same object `column_types` takes:

```yaml
options:
  enum_columns:
    documents.status:
      type: kinds.Document_Status
      import: "../kinds"
```

The row field and the parameter are the enum, or a `Maybe` of it for a
nullable column, so a caller cannot store a string or another enum's member.
The block writes one private read and one private write helper per enum. The
write binds the member's name. The read matches the text against the enum's
member names, and text that names no member is the failure
`Column_Text_Unreadable`, holding a copy of the text.

An `enum_columns` entry declares a column of the schema, not a query, so an
entry that no query parameter or result column refers to is left out. One that
names no column of any table in the schema is refused by name, and so are a
column that `column_types` declares too, one Odin type declared both as a
distinct type and as an enum, and an `enum_columns` entry on PostgreSQL, whose
enums are declared in SQL. Every distinct-type refusal from `column_types` also
applies to referenced entries.

### One runtime for several blocks

Each `sql` block in `sqlc.yaml` writes its own package, and each package declares its own `Query_Error` and runtime helpers, so a project with two blocks has two `Query_Error` types that one procedure cannot both accept. A `sqlite` block that sets `runtime_import` writes its statement files, its own `destroy_result.odin`, and its own `query_runtime.odin`, but no `query_outcomes.odin`. It names through the imported package every outcome type and each declaration that must be one copy for every block: `Statement_Runner`, `prepare_statement`, `release_statement` and `close_connection`, which share one set of kept statements per connection, and the runner's states `Statement_State`, `Statement_Ready`, `Statement_Failed`, `Statement_Not_Prepared` and `Prepared_Statement`, `Nothing_Failed`, `Expected_Result` and `destroy_query_error`. It imports that package by the last element of the path after `:` or `/`, so `"shared:queries/library"` is imported as `library`. Every failure a query of either block returns is then the imported package's `Query_Error`.

Every other runtime helper is a pure procedure or type its block's statements call: the column readers and writers, `Row_Reader`, `step_statement`, `Sqlite_Call_Failure` and the procedures that turn one failure into another. Each block writes `@(private)` copies of only the ones its own statements call, into its own `query_runtime.odin` and `query_runtime_test.odin`, so the imported package exports none of them, neither package declares a helper it never calls, and the imported package does not need to hold a helper only the dependent block's statements call.

A block that sets `runtime_import` declares no failure of its own, so setting `error_codes`, `error_messages` or `query_name_type` on it too is an error naming `runtime_import` and each of them it sets; set them on the block that generates the imported package. Its row types are still members of its outcome unions, so when that package's block sets `error_codes`, set `runtime_uses_error_codes: true` on the dependent block: each row type it declares, and each success its runtime copies declare, such as `Row_Ready`, is then written with `@(not_an_error)`, and the project compiles with `-custom-attribute:error_code,not_an_error` as it does for the imported package. sqlc runs each block alone, so the dependent block cannot read the other block's options, and this option is the one place that fact is given. A wrong value does not compile or check: `true` beside a runtime without codes writes an attribute a project without custom error-code attributes never declares, which the compiler refuses as unknown, and `false` beside one with codes leaves row members an error-code checker refuses. The option on a block without `runtime_import` is an error naming both options.

The dependent block must set the same `interrupted_reads` value as the block that generates the imported package, because its statements name that package's `Reading_Interrupted` or `Read_Stopped`, and sqlc runs each block alone, so neither block can read the other's value. A different value is a compile error naming the declaration the imported package lacks.

`runtime_import` is supported only for `sqlite`; on a `postgresql` block it is an error naming the option and the engine. A path whose last element is not an Odin identifier, is an Odin keyword, or is a name the generated code uses for another import (such as `sqlite3` for the binding or `strings` for `core:strings`) is an error too.

## The generated code

For each SQL file the plugin writes `<file>.sql.odin`, plus `query_outcomes.odin` with the error types, `destroy_result.odin` with the `destroy_result` group, `query_runtime.odin` with the helpers the queries use (private except those that must be one copy for every block), and `enums.odin` when the schema has enums. A query file named for tests adds `query_runtime_test.odin` when those queries use runtime helpers no normal-build query uses; see [Queries only tests run](#queries-only-tests-run).

With `package_per_file: true`, a SQLite block named `queries` writes `authors.sql` into `out/authors_queries`, along with that file's `destroy_result` and any conversions for distinct column types or `enum_columns`, so your program can import only the statement packages it runs. Each SQL file's stem combined with the block package (`<stem>_<package>`) must be a valid Odin identifier and not a keyword. The shared column readers and writers live at `out`, while the connection runtime and outcome types live at `out` or in the package named by `runtime_import`. Write relative imports as paths from `out`, and the generator adjusts them for each statement package. Setting `package_per_file: true` on `postgresql` is an error.

A query such as

```sql
-- name: GetAuthor :one
SELECT id, name, bio FROM authors WHERE id = $1;
```

becomes

```odin
Get_Author_Params :: struct #all_or_none {
	id: i64,
}

Get_Author_Row :: struct #all_or_none {
	id: i64,
	name: string,
	bio: Maybe(string),
}

Get_Author_Result :: union #no_nil {
	Get_Author_Row,
	Query_Error,
}

@(require_results)
get_author :: proc(connection: pq.Conn, params: Get_Author_Params, allocator := context.allocator) -> Get_Author_Result
```

and is read with a `switch`:

```odin
result := queries.get_author(connection, queries.Get_Author_Params{id = 1})
defer queries.destroy_result(result)
switch outcome in result {
case queries.Get_Author_Row:
	fmt.println(outcome.name)
case queries.Query_Error:
	fmt.println(outcome.query_name, outcome.failure)
}
```

| Command | Success member |
|---|---|
| `:one` | the row struct; no row is the failure `Row_Not_Found` |
| `:many` | `<Query>_Rows`, whose `rows` field holds the row structs in the order they were read |
| `:exec` | `Executed` |
| `:execrows` | `Rows_Affected`, with the `count` of changed rows |

A query with parameters takes one `<Query>_Params` struct, so two parameters of one type cannot be swapped. The SQLite procedures take `database: ^sqlite3.Connection` in place of the PostgreSQL `connection: pq.Conn`.

### Failures

`Query_Error` holds the query's name and a `Query_Failure` union. The name is a `string`, or the distinct type `query_name_type` names, for a project that prints only text of types it declared:

```yaml
options:
  query_name_type:
    type: kinds.Query_Name
    import: "../kinds"
```

`query_outcomes.odin` then imports that package by its qualifier, once, and declares `query_name: kinds.Query_Name`. Each query builds its `Query_Error` with its name as a string constant, which Odin gives the field's type. Generation refuses, naming the option, a type that is not a qualifier and a type name, a qualifier that is an Odin keyword or a name the generated code uses for another import, an object with no `import`, and a qualifier a `column_types` or `enum_columns` entry imports from another path.

Each `Query_Failure` member carries the facts the code had when it failed.

On PostgreSQL, `Query_Failure` holds `Server_Error` with severity, SQL state, message, detail and hint; `Client_Error` with libpq's message when the server sent no SQL state; `Unexpected_Result_Status`; `Column_Count_Mismatch`; `Row_Not_Found`; `Column_Text_Unreadable` with column name, Odin type and text; `Affected_Row_Count_Unreadable`; and `Allocation_Failure`.

On SQLite, `Query_Failure` holds `Sqlite_Error` with the failing operation, result code, extended result code and message; `Column_Count_Mismatch`; `Row_Not_Found`; `Column_Storage_Mismatch` with column name, Odin type and the SQLite storage class received; `Column_Text_Unreadable`; `Column_Integer_Unreadable`; `Allocation_Failure`; and, when `interrupted_reads: count_rows`, `Read_Stopped`. Outside `Query_Failure`, SQLite also declares `Column_Read_Failed`, which the row reader uses to hold the first column failure and its `Column_Failed` while reading a row.

A SQLite `:one` or `:many` query can fail after it began reading its result: a step after some rows, a column's value, the copy of a text or blob, or the append of a finished row. A failure before any row was read, such as a prepare, bind or first step failure, is `Query_Error` alone. What a later failure returns is the block's `interrupted_reads` option. With either value, the failure names its column in a `Failed_Column`: `Column_Failed`, with the column's `column_name` and its `column_number`, a `Column_Number` counted from 0, when a column's value or its copy failed; `No_Column_Failed` when a step or an append did.

With `return_rows`, the default, the query returns `Reading_Interrupted(<Reading>)`, a third member of its outcome beside the success and `Query_Error`. It holds `read_so_far`, what the query read, `query_error`, the failure that stopped it, and `failed_column`, a `Failed_Column`. For `:one` the reading is the row struct; for `:many` it is `<Query>_Read_So_Far`, whose `rows` holds the rows it finished and whose `unfinished_row` holds the row it was reading when a column or the append of that row failed. In a row being read, the columns before the one that failed hold what was read, and the reader stops reading and copying remaining columns, leaving that column and every later one at their zero value or absent when nullable. With `error_codes`, `Reading_Interrupted` takes a code and a message of its own.

With `count_rows`, each `:one` and `:many` outcome has two members, the success and `Query_Error`. The query frees what it read with its own destroyer and returns a `Query_Error` whose failure is `Read_Stopped`, which holds:

- `stopped_by`, a `Read_Failure`: the `Sqlite_Error`, `Column_Storage_Mismatch`, `Column_Text_Unreadable`, `Column_Integer_Unreadable` or `Allocation_Failure` that stopped the read.
- `rows_completed`, a `Rows_Completed`: the number of rows the query finished before the failure, always 0 for `:one`.
- `failed_column`, a `Failed_Column`.

The block then declares no `Reading_Interrupted`, and with `error_codes`, `Read_Stopped` takes a code and a message of its own and `Reading_Interrupted` is no failure the block holds.

#### Error codes

Every failure listed above (including `Query_Error`, `Column_Read_Failed` on SQLite, and whichever of `Reading_Interrupted` or `Read_Stopped` the block's `interrupted_reads` selects) takes one code from `error_codes` and one message from `error_messages`, and a block gives both or neither. The message is written as the last line of the failure's comment, above its code:

```odin
// Row_Not_Found is a :one query that returned no rows.
// @message The library holds no such entry.
@(error_code = "LB-1004")
Row_Not_Found :: struct #all_or_none {}
```

The plugin writes each message as given. A project's error-code checker validates each placeholder against the failure's fields, such as `{rows_completed, plural, one {# row} other {# rows}}` on `Read_Stopped`. Each member of a union a failure holds that is no failure itself, such as `Column_Failed` and the step a `Sqlite_Error` names, is written with `@(not_an_error)`.

### Memory

Texts, byte slices, row slices and error messages are copied with the `allocator` argument, which defaults to `context.allocator`. Free an outcome with `destroy_result(outcome, allocator)`, a procedure group over one private destroyer per query that picks the destroyer by the outcome's type. A query whose outcome you never free leaves no unused procedure behind, so the package passes `-vet-unused-procedures` whichever outcomes you free. A query named `DestroyResult`, whose procedure would be `destroy_result`, is refused. `destroy_query_error(failure, allocator)` frees a `Query_Error` you keep on its own: on PostgreSQL it frees the strings copied for `Server_Error`, `Client_Error`, `Column_Text_Unreadable` and `Affected_Row_Count_Unreadable`, and on SQLite it frees `Sqlite_Error.message` and `Column_Text_Unreadable.text`, including when either is wrapped inside `Read_Stopped`. A SQLite query's `destroy_result` also frees everything a `Reading_Interrupted` holds. A PostgreSQL query that fails part way through a result leaves what it copied so far, so pass an arena and free it once you are done with the result.

### Queries only tests run

Put the queries only your tests run, such as statements that seed a table, in a query file whose name ends `_test.sql`, and list it in `queries`:

```yaml
queries:
  - db/queries
  - db/test_queries/fixtures_test.sql
```

Its procedures are written to `fixtures_test.sql.odin`, whose first line is `#+test`, so `odin build` and `odin check` leave them out and only `odin test` compiles them. Runtime helpers that only those procedures use go to `query_runtime_test.odin`, also `#+test`, and `destroy_result` names their destroyers only under `when ODIN_TEST`. A normal build therefore holds none of them, and `-vet-unused-procedures` does not report them in it.

## Types

SQL enums become Odin `enum`s, with a read-only `<ENUM>_TEXT` table of each member's SQL text. Other types follow this table, which the tests check against `internal/typemapping/sql_types.tsv`:

<!-- type table start: generated from internal/typemapping/sql_types.tsv -->
| Engine | SQL types | Odin type | Read helper | Write helper |
|---|---|---|---|---|
| postgresql | `blob`, `bytea`, `pg_catalog.bytea` | `[]u8` | `read_bytes` | `write_bytes` |
| postgresql | `bool`, `boolean`, `pg_catalog.bool` | `bool` | `read_bool` | `write_bool` |
| postgresql | `float4`, `pg_catalog.float4`, `real` | `f32` | `read_f32` | `write_f32` |
| postgresql | `double precision`, `float`, `float8`, `pg_catalog.float8` | `f64` | `read_f64` | `write_f64` |
| postgresql | `int2`, `pg_catalog.int2`, `pg_catalog.serial2`, `serial2`, `smallint`, `smallserial` | `i16` | `read_i16` | `write_i16` |
| postgresql | `int`, `int4`, `integer`, `pg_catalog.int4`, `pg_catalog.serial4`, `serial`, `serial4` | `i32` | `read_i32` | `write_i32` |
| postgresql | `bigint`, `bigserial`, `int8`, `pg_catalog.int8`, `pg_catalog.serial8`, `serial8` | `i64` | `read_i64` | `write_i64` |
| postgresql | `citext`, `name`, `pg_catalog.bpchar`, `pg_catalog.varchar`, `string`, `text` | `string` | `read_text` | `write_text` |
| sqlite | `blob` | `[]u8` | `read_bytes` | `write_bytes` |
| sqlite | `bool`, `boolean` | `bool` | `read_bool` | `write_bool` |
| sqlite | `double`, `doubleprecision`, `float`, `real` | `f64` | `read_f64` | `write_f64` |
| sqlite | `bigint`, `int`, `int2`, `int8`, `integer`, `mediumint`, `smallint`, `tinyint`, `unsignedbigint` | `i64` | `read_i64` | `write_i64` |
| sqlite | `character`, `clob`, `nativecharacter`, `nchar`, `nvarchar`, `text`, `varchar`, `varyingcharacter` | `string` | `read_text` | `write_text` |
<!-- type table end -->

Not mapped yet, and so a generation error: dates and times, `numeric`, `uuid`, `json`, arrays, `sqlc.slice`, `sqlc.embed`, and the commands `:execresult`, `:execlastid`, `:copyfrom` and the `:batch` commands. sqlc's SQLite engine has no enum type, so a SQLite request whose catalog carries one is refused, naming the enum.

## Contributing

Pull requests that add missing types, commands or engines are welcome if they keep the guarantees above and follow [CONTRIBUTING.md](CONTRIBUTING.md).

## Versioning

Releases follow semantic versioning. Before `v1.0.0`, changes that break generated Odin signatures, outcome types or `sqlc.yaml` options bump the minor version, and backwards-compatible additions or bug fixes bump the patch version. From `v1.0.0` onward, breaking changes bump the major version, backwards-compatible additions bump the minor version, and bug fixes bump the patch version.

## License

[Apache License 2.0](LICENSE)
