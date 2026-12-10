// SQLite's C interface, as much of it as the generated query code and test
// harness call.
//
// This package is the one place `foreign` is written. `rawptr` is SQLite's own
// `void *` and appears here in the signatures that carry one; a caller writes
// `rawptr` only to hand SQLite the user data it will give back untouched.
// Odin's vendor collection has no SQLite package, so these declarations are the
// whole of the glue: the library itself is the machine's `libsqlite3`, and
// nothing here reimplements any part of it.
//
// The names and the shapes are the ones `sqlc-gen-odin` generates calls
// against, so the generated query code compiles against this package without a
// shim: `Connection`, `Statement`, `Result_Code` and `Destructor` by those
// names, procedures without SQLite's `sqlite3_` prefix, and `^Connection` as a
// connection handle. A procedure keeps SQLite's own spelling otherwise,
// including `_v2`, so a reader can take a call straight to that function's page
// in SQLite's documentation.
//
// Authored rather than vendored so the binding stays small and passes strict
// Odin vet and style flags with every declaration accounted for.
package sqlite3

import "core:c"

foreign import sqlite3 "system:sqlite3"

// An open database connection, held as `^Connection`. SQLite never shows what
// is behind the handle, so neither does this.
Connection :: struct #all_or_none {}

// A prepared statement, held as `^Statement`.
Statement :: struct #all_or_none {}

// One argument handed to a function this program registered with SQLite.
Value :: struct #all_or_none {}

// The call in progress inside a registered function, which the function
// answers through.
Function_Context :: struct #all_or_none {}

// What SQLite does with the bytes a bound value points at.
//
// `Static` promises the bytes outlive the statement, so SQLite reads them where
// they are. `Transient` tells SQLite to copy them before the call returns,
// which is what a caller whose bytes are about to be freed must say.
Destructor_Behavior :: enum int {
	Static    = 0,
	Transient = -1,
}

// SQLite's last argument to a bind call: either one of the two behaviours above
// or a function that frees the bytes. It is a union of the two because that is
// what C declares; SQLite reads the small integers as behaviours and anything
// else as a function pointer.
Destructor :: struct #raw_union {
	callback:  proc(bytes: rawptr),
	behaviour: Destructor_Behavior,
}

// What SQLite answered. The base codes are SQLite's own list; the extended
// codes below them separate constraint failures, and each carries its base
// code in its low eight bits.
Result_Code :: enum c.int {
	Ok                     = 0,
	Error                  = 1,
	Internal               = 2,
	Permission             = 3,
	Abort                  = 4,
	Busy                   = 5,
	Locked                 = 6,
	No_Memory              = 7,
	Read_Only              = 8,
	Interrupt              = 9,
	Io_Error               = 10,
	Corrupt                = 11,
	Not_Found              = 12,
	Full                   = 13,
	Cannot_Open            = 14,
	Protocol               = 15,
	Empty                  = 16,
	Schema_Changed         = 17,
	Too_Big                = 18,
	Constraint             = 19,
	Mismatch               = 20,
	Misuse                 = 21,
	No_Large_File_Support  = 22,
	Authorization          = 23,
	Format                 = 24,
	Range                  = 25,
	Not_A_Database         = 26,
	Notice                 = 27,
	Warning                = 28,
	Row                    = 100,
	Done                   = 101,
	Constraint_Check       = 275,
	Constraint_Foreign_Key = 787,
	Constraint_Not_Null    = 1299,
	Constraint_Primary_Key = 1555,
	Constraint_Trigger     = 1811,
	Constraint_Unique      = 2067,
}

// The storage class a column's value actually has, which is a property of the
// value rather than of the column: SQLite declares a type but stores whatever
// was written.
Storage_Class :: enum c.int {
	Integer = 1,
	Float   = 2,
	Text    = 3,
	Blob    = 4,
	Null    = 5,
}

// Flags for `open_v2`. The operating system can open a protected file
// read-only even when asked for read-write access.
OPEN_READWRITE :: c.int(0x00000002)
OPEN_CREATE :: c.int(0x00000004)

// Access SQLite actually granted to an attached database.
Database_Access :: enum c.int {
	Not_Attached = -1,
	Read_Write   = 0,
	Read_Only    = 1,
}

// How a registered function's text is encoded, and the promise that the same
// argument always produces the same answer, which lets SQLite use the function
// in an index.
UTF8 :: c.int(1)
DETERMINISTIC :: c.int(0x000000800)

// `SQLITE_PREPARE_PERSISTENT`: the statement will be kept and run many times,
// so SQLite allocates it where a long-lived allocation belongs.
PREPARE_PERSISTENT :: c.uint(0x01)

// A process-wide setting SQLite accepts only before its first use.
@(private)
Config_Option :: enum c.int {
	// `SQLITE_CONFIG_MEMSTATUS`: whether SQLite counts the bytes it allocates,
	// under one mutex the whole process shares.
	Memory_Statistics = 9,
}

@(default_calling_convention = "c", link_prefix = "sqlite3_")
foreign sqlite3 {
	// Settings for the whole process, and the allocation count one of them
	// turns off.
	@(private)
	config :: proc(option: Config_Option, #c_vararg arguments: ..any) -> Result_Code ---
	memory_used :: proc() -> i64 ---

	// Opening, closing, and what went wrong.
	open_v2 :: proc(file_path: cstring, connection: ^^Connection, flags: c.int, virtual_file_system: cstring) -> Result_Code ---
	db_readonly :: proc(connection: ^Connection, database_name: cstring) -> Database_Access ---
	close_v2 :: proc(connection: ^Connection) -> Result_Code ---
	errmsg :: proc(connection: ^Connection) -> cstring ---
	extended_errcode :: proc(connection: ^Connection) -> Result_Code ---
	changes64 :: proc(connection: ^Connection) -> i64 ---

	// Running a whole script, such as initializing a schema or configuring a
	// connection.
	exec :: proc(connection: ^Connection, statements: cstring, row_callback: rawptr, row_callback_data: rawptr, error_message: ^cstring) -> Result_Code ---

	// The extension that supplies the `vec0` virtual-table module.
	enable_load_extension :: proc(connection: ^Connection, on: c.int) -> Result_Code ---
	load_extension :: proc(connection: ^Connection, file_path: cstring, entry_point: cstring, error_message: ^cstring) -> Result_Code ---
	// The allocation returned through load_extension's error_message parameter.
	@(link_name = "sqlite3_free")
	free_error_message :: proc(message: cstring) ---

	// Registering custom SQL scalar functions and answering calls to them.
	create_function_v2 :: proc(connection: ^Connection, function_name: cstring, argument_count: c.int, text_encoding: c.int, application_data: rawptr, call: proc "c" (function_context: ^Function_Context, argument_count: c.int, arguments: [^]^Value), step: rawptr, final: rawptr, destroy: rawptr) -> Result_Code ---
	value_text :: proc(value: ^Value) -> cstring ---
	value_type :: proc(value: ^Value) -> Storage_Class ---
	result_text :: proc(function_context: ^Function_Context, text: cstring, byte_count: c.int, destructor: Destructor) ---
	result_null :: proc(function_context: ^Function_Context) ---
	result_error :: proc(function_context: ^Function_Context, message: cstring, byte_count: c.int) ---

	// One statement's life.
	prepare_v2 :: proc(connection: ^Connection, statement_text: cstring, byte_count: c.int, statement: ^Maybe(^Statement), unused_tail: ^^cstring) -> Result_Code ---
	prepare_v3 :: proc(connection: ^Connection, statement_text: cstring, byte_count: c.int, prepare_flags: c.uint, statement: ^Maybe(^Statement), unused_tail: ^^cstring) -> Result_Code ---
	step :: proc(statement: ^Statement) -> Result_Code ---
	// Puts a stepped statement back where it started, so a statement prepared
	// once can be run again with new parameters. Its bindings survive the
	// reset, and every one is written again before the next run. The code it
	// returns is the code the last run ended with, which the caller has already
	// read, so nothing reads it here.
	reset :: proc(statement: ^Statement) -> Result_Code ---
	// Sets every parameter of a statement back to NULL, so a kept statement
	// holds no pointer into text its last run was given.
	clear_bindings :: proc(statement: ^Statement) -> Result_Code ---
	finalize :: proc(statement: ^Statement) -> Result_Code ---

	// Binding a parameter.
	bind_int64 :: proc(statement: ^Statement, parameter_number: c.int, value: i64) -> Result_Code ---
	bind_double :: proc(statement: ^Statement, parameter_number: c.int, value: f64) -> Result_Code ---
	bind_null :: proc(statement: ^Statement, parameter_number: c.int) -> Result_Code ---
	bind_text :: proc(statement: ^Statement, parameter_number: c.int, text: cstring, byte_count: c.int, destructor: Destructor) -> Result_Code ---
	bind_text64 :: proc(statement: ^Statement, parameter_number: c.int, text: cstring, byte_count: i64, destructor: Destructor, encoding: c.uchar) -> Result_Code ---
	bind_blob64 :: proc(statement: ^Statement, parameter_number: c.int, bytes: rawptr, byte_count: i64, destructor: Destructor) -> Result_Code ---
	bind_zeroblob :: proc(statement: ^Statement, parameter_number: c.int, byte_count: c.int) -> Result_Code ---

	// Reading a column of the row `step` stopped on.
	column_count :: proc(statement: ^Statement) -> c.int ---
	column_type :: proc(statement: ^Statement, column_index: c.int) -> Storage_Class ---
	column_text :: proc(statement: ^Statement, column_index: c.int) -> cstring ---
	column_blob :: proc(statement: ^Statement, column_index: c.int) -> [^]u8 ---
	column_bytes :: proc(statement: ^Statement, column_index: c.int) -> c.int ---
	column_double :: proc(statement: ^Statement, column_index: c.int) -> f64 ---
	column_int64 :: proc(statement: ^Statement, column_index: c.int) -> i64 ---
}
