// SQLite's VFS owns the identity behind its already-open connection.
package sqlite3

import "core:c"

foreign import sqlite3 "system:sqlite3"

// The VFS confirms its open file remains at the pathname SQLite opened.
Open_File_At_Its_Path :: struct #all_or_none {}

// The open file was renamed, replaced or deleted after SQLite opened it.
Open_File_Moved :: struct #all_or_none {}

// The VFS did not establish whether its open file moved.
Open_File_Movement_Refused :: struct #all_or_none {
	result_code:       Result_Code,
	reported_movement: c.int,
}

// SQLite returned success but no documented zero-or-one answer.
Open_File_Movement_Unrecognized :: struct #all_or_none {
	reported_movement: c.int,
}

// The exact result of SQLITE_FCNTL_HAS_MOVED on the main database.
Open_File_Path_Outcome :: union #no_nil {
	Open_File_At_Its_Path,
	Open_File_Moved,
	Open_File_Movement_Refused,
	Open_File_Movement_Unrecognized,
}

@(private, default_calling_convention = "c")
foreign sqlite3 {
	@(link_name = "sqlite3_file_control")
	read_file_movement :: proc(connection: ^Connection, database: cstring, operation: c.int, movement: ^c.int) -> Result_Code ---
}

// Ask the VFS whether this connection still names the file at its opened path.
// @param connection: the open database whose file identity is being observed.
// @returns: the VFS answer or its returned code and untouched answer marker.
// @why: fstat on a later pathname open alone could identify a replacement file.
//     https://sqlite.org/c3ref/c_fcntl_begin_atomic_write.html
@(require_results)
read_open_files_path :: proc(connection: ^Connection) -> Open_File_Path_Outcome {
	movement := c.int(-1)
	answer := read_file_movement(connection, "main", 20, &movement)
	if answer != .Ok {
		return Open_File_Movement_Refused{result_code = answer, reported_movement = movement}
	}
	switch movement {
	case 0:
		return Open_File_At_Its_Path{}
	case 1:
		return Open_File_Moved{}
	case:
		return Open_File_Movement_Unrecognized{reported_movement = movement}
	}
	unreachable()
}
