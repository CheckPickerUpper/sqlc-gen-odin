# Contributing to sqlc-gen-odin

Only the SQL types, commands, and engines listed in [README.md](README.md) are implemented so far. Pull requests adding others are welcome if they follow these rules:

- Keep every guarantee in [README.md](README.md): never fall back to `string` or `rawptr`, return named `union #no_nil` outcomes with `@(require_results)` and `#all_or_none` structs, and keep the generated code passing the strict `odin check` flags.
- Add the matching type row, golden case, consumer (and runtime claims when behavior at run time matters), and pass `make check` with no test over 500ms.
- Open an issue first before larger features (such as a new database engine, `sqlc.slice`, or `sqlc.embed`) so the generated Odin shape is agreed on before writing code.
- Sign off every commit with `git commit -s`.

## What you need

- Go, at the version `go.mod` names
- sqlc, built with `go build ./cmd/sqlc` from the `main` branch of
  [CheckPickerUpper/sqlc](https://github.com/CheckPickerUpper/sqlc), a fork of
  `sqlc-dev/sqlc`. No sqlc release can read the test schemas: v1.31.1 reports a
  `CREATE VIRTUAL TABLE` whose module it does not know as a syntax error and
  then analyses none of the file's queries, and it drops the hidden columns of
  fts5 and vec0 tables. The fork's `main` is upstream plus the commits that fix
  those.
- The Odin compiler (`dev-2026-12` or newer)
- gotestsum
- make

## The check

```sh
make check
```

This is the whole check, and it runs on your machine; the repository has no CI. It refuses unformatted Go, runs `go vet`, builds the WebAssembly plugin, runs every test with `gotestsum --jsonfile bin/test-results.json -- -trimpath ./...`, and then reads each test's elapsed time out of that results file and reports every test that took 500ms or longer.

The tests are:

- **Golden tests** (`TestGenerateMatchesGolden`): for each folder `testdata/<engine>/<shape>/`, the plugin generates from the request sqlc sends for the folder's `sqlc.yaml`, `schema.sql`, `query.sql` and any other `.sql` query file its `sqlc.yaml` lists, and every generated file must equal the folder's `generated/`. A folder that holds `expected_error.txt` instead expects generation to fail with that message.
- **Odin check** (`TestExpectedOdinPassesOdinCheck`): one `odin check` compiles a program that imports every case's `consumer/`, a package whose `use_queries` calls each generated procedure and reads its result, with `-vet -strict-style -vet-cast -vet-using-param -vet-unused-procedures -disallow-do -warnings-as-errors` against the pinned bindings. `-vet-unused-procedures` needs `-vet-packages`, so the test names every generated and consumer package. Without the consumers, every generated procedure would count as unused. One program can import every case only because each case's packages have their own names: the generated package is `<engine>_<shape>`, set by the `package` option, and its consumer is `<engine>_<shape>_consumer`.
- **One runtime for two blocks** (`TestRuntimeImportBlockDeclaresOnlyPrivateRuntimeCopies`): the `sqlite/runtime_import` case names `sqlite/runtime_owner`'s generated package with `runtime_import`. The test generates its request as sqlc sends it and again with that option removed, and checks that with the option the block writes no `query_outcomes.odin`, and that each name it shares with the runtime files it writes without the option is a `@(private)` copy in its own runtime files. `TestImportedRuntimeExportsOnlyWhatItsDependentsName` reads every golden case that imports another's runtime and checks that each public declaration in the owning case's runtime files is one the runtime exports, its outcome types and the `owner_runtime` declarations, or one the dependent names through the owner's package. `TestBlockRuntimeNamesTheOwnersExportsThroughItsImport` renders every `block_runtime` piece for an importing block and checks that none names an export without the owner's package, and `TestFromRuntimeRefusesEveryBlockRuntimeDeclaration` checks that `fromRuntime`, the template function that qualifies an export, refuses every name a `block_runtime` piece declares. The case's consumer passes a failure from either package to one procedure that takes `runtime_owner`'s `Query_Error`, so the Odin check compiles that claim. `sqlite/runtime_import_error_codes` imports the `sqlite/error_codes` case's package, whose failures carry codes, with `runtime_uses_error_codes: true`, so the Odin check compiles its marked row types. `TestRuntimeImportBlockMarksNoRowWhenItsRuntimeUsesNoErrorCodes` generates `sqlite/runtime_import` with the option `false` and checks that no file carries `@(not_an_error)`, and `TestRowsMarkedForARuntimeWithoutErrorCodesDoNotCompile` generates it with the option `true` and checks that the strict flags, without `-custom-attribute`, refuse each marked row and nothing else.
- **Interrupted reads** (`TestReturnRowsWritesWhatTheDefaultWrites`): every SQLite case that sets no `interrupted_reads` is generated again with `return_rows` and must equal its `generated/`. `sqlite/counted_reads` sets `count_rows`, and its runtime claims free what a stopped read read and count its rows; `sqlite/counted_reads_import` imports its package with the same value, so the Odin check compiles each `Read_Stopped` name through the imported package.
- **Runtime claims** (`TestGeneratedQueriesRunAsTheirCasesClaim`): a case that holds `runtime/`, a `main` package named `<engine>_<shape>_runtime`, has it built with the same strict flags and run with `odin run`, linking the machine's `libsqlite3`. Each claim in it calls the case's generated queries on a scratch in-memory database with a tracking allocator, frees the outcome with `destroy_result`, and the program prints each claim whose outcome or leftover allocations differ from what it names and exits with the number broken. It is a program rather than `odin test`, because `core:testing`'s runner adds about 250ms to the build.
- **The type table** (`internal/typemapping`): the README's type table must be the one rendered from `sql_types.tsv`.
- **Generation errors** (`internal/generation`): requests whose Odin would not compile, or would mean something else, fail with an error naming the cause.
- **The duration limit** (`internal/testresults`): the limit itself, over fixture events — which tests it reports, that it reports the slowest first, that a test over the limit is reported with its time and fails nothing, and that it refuses results holding no test rather than passing over nothing.

sqlc's request for a case is cached in `$XDG_CACHE_HOME/sqlc-gen-odin/sqlc-requests/` (`~/.cache` by default), keyed by the output of `sqlc version` and the bytes of the case's input files: `sqlc.yaml`, `schema.sql`, `query.sql`, then its other `.sql` files in name order. On a miss the test runs `sqlc generate` once, in a scratch copy of the inputs, with the test binary itself as the process plugin `sqlc-gen-odin`: run under that name, the binary writes the request sqlc sent and answers with no files. Every run then generates in-process from the cached request, so the plugin under test is always the code the test binary was built from. sqlc's PostgreSQL parser takes about half a second per run, so a cold cache makes the first run slower; nothing else changes.

### Every test is meant to stay under 500ms

`go run ./cmd/test-duration-limit bin/test-results.json`, the last step of `make check`, names every test whose elapsed time reached 500ms, with that time, and exits 0. It exits nonzero only when it cannot read the results file. A test's elapsed time depends on how loaded the machine is, so a run that failed over one would pass on a rerun; the limit reports, and the report is what a slow test is fixed from. Nothing else times a test: `go test` keeps its default timeout, which only ends a hang.

It judges only what the run measured. `go test` reports a test's elapsed time as wall clock since it last resumed, so overlapping tests each report the whole group's duration: the golden cases therefore run one at a time, and a test that still reaches the limit really spent that time. A package answered from go's test cache replays the elapsed times of the run that recorded them, so this step names that package as unmeasured and leaves its tests out, rather than reporting timings nobody took. `internal/testresults` owns the limit, as its `Limit` constant.

There is no slow lane, no skip, no retry and no raised limit. A test the report names is doing work it can stop repeating: it starts a process it could call in-process, builds something a cached fixture already holds, or waits for a duration instead of an event. Remove that work.

To rewrite every expected output and the README table after a deliberate change, run the tests with `-update`, then read the diff:

```sh
gotestsum --jsonfile bin/test-results.json -- -trimpath ./... -update
```

## Building the plugin

```sh
make wasm
```

writes `bin/sqlc-gen-odin.wasm` and prints its SHA-256. The same code also builds as a native process plugin with `go build -o bin/sqlc-gen-odin .`.

## Releases

A release is the `.wasm` file and its SHA-256. Users name both in `sqlc.yaml`:

```yaml
plugins:
  - name: odin
    wasm:
      url: https://github.com/CheckPickerUpper/sqlc-gen-odin/releases/download/<version>/sqlc-gen-odin.wasm
      sha256: <the SHA-256 make wasm printed>
```

## Adding a type mapping

1. Add one row to `internal/typemapping/sql_types.tsv`: the engine, the SQL type as sqlc reports it (PostgreSQL: `schema.name` when sqlc gives a schema, such as `pg_catalog.int8`; SQLite: the declared type in lowercase without its size, such as `varchar`), the Odin type, and the read and write helpers. Rows stay sorted by engine, then SQL type; the table refuses a row out of order, a duplicate or an empty cell.
2. When the Odin type is new for the engine, add its helpers as one file each: `internal/generation/templates/<engine>/block_runtime/read_<type>.odin.tmpl` and `write_<type>.odin.tmpl`, each declared `@(private)`. A SQLite helper that names an outcome type or `Statement_Runner` names it as `{{ fromRuntime "Statement_Runner" }}`, so a block that imports another package's runtime names it through that package. A test refuses a row naming a helper no file declares. The generated `query_runtime.odin` holds only the helpers the queries use, because `-vet-unused-procedures` refuses the rest.
3. Add the type to `testdata/<engine>/every_type/`, NOT NULL and nullable, and to its consumer.
4. Run the tests with `-update`, then `make check`.

## Adding a query shape

Add one folder, `testdata/<engine>/<shape>/`, with:

- `sqlc.yaml`, copied from a sibling, with the `package` option set to `<engine>_<shape>`;
- `schema.sql` and `query.sql`, and any other query file the shape needs, such as a test-only `fixtures_test.sql`, listed under `queries` in `sqlc.yaml`;
- `consumer/consumer.odin`, package `<engine>_<shape>_consumer`, whose `use_queries` procedure calls every generated procedure and switches on its result;
- for a shape whose claim is about what the generated code does when it runs, such as what a failed query leaves allocated, `runtime/claims.odin`, package `<engine>_<shape>_runtime`, whose `broken_claims` procedure runs each claim on a tracked database from `testdata/sqlite/claims`, which judges it, and returns `count_broken` of the outcomes;
- for a shape that must fail, an empty `expected_error.txt` and no consumer.

Run the tests with `-update` to write `generated/` or `expected_error.txt`, read what it wrote, then run `make check`.

## The pinned bindings

Odin has no package registry, so the generated code imports the binding package the user's project supplies, named by the `binding_import` option. The tests use pinned copies under `testdata/bindings/`, each under its source's license:

| Folder | Upstream | Commit | License | Copied |
|---|---|---|---|---|
| `odin-postgresql` | [laytan/odin-postgresql](https://github.com/laytan/odin-postgresql) | `9d82bb88e99fd2d47aac57c00e9e6f9aabf48238` (2025-05-15) | MIT | `pq.odin`, `LICENSE` |
| `sqlite3` | Minimal SQLite C binding maintained in this repository | — | Apache-2.0 | `c_declarations.odin`, `reading_whether_the_open_file_moved.odin`, `turning_off_the_allocation_counters.odin` |

`odin check` does not link; a program that runs the generated SQLite code links the machine's `libsqlite3`, which the binding names as `system:sqlite3`.

Why a local SQLite binding: the generated code keeps each prepared statement for the next run, so it calls `sqlite3_prepare_v3`, `sqlite3_reset` and `sqlite3_clear_bindings`, which `saenai255/odin-sqlite3` does not bind. The bundled binding declares every call listed under `README.md`'s "The SQLite binding", so the tests compile and run the generated code against the exact interface it uses.

To move a binding to a newer commit, copy the same files from that commit, update the table above, and run `make check`.

## Commits

Sign off every commit with `git commit -s`. The sign-off certifies the [Developer Certificate of Origin](https://developercertificate.org/): that you wrote the change or have the right to submit it under the project's license.
