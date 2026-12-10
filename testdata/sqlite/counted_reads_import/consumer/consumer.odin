package sqlite_counted_reads_import_consumer

import "core:fmt"
import sqlite3 "bindings:sqlite3"
import owner "cases:sqlite/counted_reads/generated"
import queries "../generated"

// use_queries calls every generated procedure of this case, whose failures
// are the counted_reads package's Query_Error, Read_Stopped included.
use_queries :: proc() {
	database: ^sqlite3.Connection = {}
	if sqlite3.open_v2(":memory:", &database, sqlite3.OPEN_READWRITE | sqlite3.OPEN_CREATE, nil) != .Ok {
		return
	}
	defer if owner.close_connection(database) != .Ok {
		fmt.println("closing the connection failed")
	}
	get_author_nickname_outcome := queries.get_author_nickname(database, queries.Get_Author_Nickname_Params{id = 1})
	defer queries.destroy_result(get_author_nickname_outcome)
	switch outcome in get_author_nickname_outcome {
	case queries.Get_Author_Nickname_Row:
		fmt.println(outcome.name, outcome.nickname)
	case owner.Query_Error:
		report_failure(outcome)
	}
	list_active_authors_outcome := queries.list_active_authors(database)
	defer queries.destroy_result(list_active_authors_outcome)
	switch outcome in list_active_authors_outcome {
	case queries.List_Active_Authors_Rows:
		fmt.println(len(outcome.rows))
	case owner.Query_Error:
		report_failure(outcome)
	}
}

// report_failure reads a failure of this case's queries, and the rows a read
// that stopped completed.
report_failure :: proc(failed: owner.Query_Error) {
	switch failure in failed.failure {
	case owner.Read_Stopped:
		fmt.println(failed.query_name, failure.stopped_by, failure.rows_completed)
	case owner.Sqlite_Error, owner.Column_Count_Mismatch, owner.Row_Not_Found, owner.Column_Storage_Mismatch, owner.Column_Text_Unreadable, owner.Column_Integer_Unreadable, owner.Allocation_Failure:
		fmt.println(failed.query_name, failure)
	}
}
