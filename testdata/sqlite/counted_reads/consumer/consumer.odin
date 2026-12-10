package sqlite_counted_reads_consumer

import "core:fmt"
import sqlite3 "bindings:sqlite3"
import queries "../generated"

// use_queries calls every generated procedure of this case, reads its result,
// including how far a read that stopped got, and frees what that result owns.
use_queries :: proc() {
	database: ^sqlite3.Connection = {}
	if sqlite3.open_v2(":memory:", &database, sqlite3.OPEN_READWRITE | sqlite3.OPEN_CREATE, nil) != .Ok {
		return
	}
	defer if queries.close_connection(database) != .Ok {
		fmt.println("closing the connection failed")
	}
	list_author_names_outcome := queries.list_author_names(database)
	defer queries.destroy_result(list_author_names_outcome)
	switch outcome in list_author_names_outcome {
	case queries.List_Author_Names_Rows:
		for row in outcome.rows {
			fmt.println(row.id, row.name, row.nickname)
		}
	case queries.Query_Error:
		report_failure(outcome)
	}
	list_author_magnitudes_outcome := queries.list_author_magnitudes(database)
	defer queries.destroy_result(list_author_magnitudes_outcome)
	switch outcome in list_author_magnitudes_outcome {
	case queries.List_Author_Magnitudes_Rows:
		for row in outcome.rows {
			fmt.println(row.id, row.name, row.magnitude)
		}
	case queries.Query_Error:
		report_failure(outcome)
	}
	get_author_standing_outcome := queries.get_author_standing(database, queries.Get_Author_Standing_Params{id = 1})
	defer queries.destroy_result(get_author_standing_outcome)
	switch outcome in get_author_standing_outcome {
	case queries.Get_Author_Standing_Row:
		fmt.println(outcome.name, outcome.nickname, outcome.active)
	case queries.Query_Error:
		report_failure(outcome)
	}
}

// report_failure prints a failure, and for a read that stopped, the rows it
// completed and the column that stopped it.
report_failure :: proc(failed: queries.Query_Error) {
	switch failure in failed.failure {
	case queries.Read_Stopped:
		switch column in failure.failed_column {
		case queries.Column_Failed:
			fmt.println(failed.query_name, failure.stopped_by, failure.rows_completed, column.column_name, column.column_number)
		case queries.No_Column_Failed:
			fmt.println(failed.query_name, failure.stopped_by, failure.rows_completed)
		}
	case queries.Sqlite_Error,
	     queries.Column_Count_Mismatch,
	     queries.Row_Not_Found,
	     queries.Column_Storage_Mismatch,
	     queries.Column_Text_Unreadable,
	     queries.Column_Integer_Unreadable,
	     queries.Allocation_Failure:
		fmt.println(failed.query_name, failure)
	}
}
