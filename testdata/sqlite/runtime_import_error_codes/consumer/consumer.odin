package sqlite_runtime_import_error_codes_consumer

import "core:fmt"
import sqlite3 "bindings:sqlite3"
import owner "cases:sqlite/error_codes/generated"
import queries "../generated"

// use_queries calls every generated procedure of this case, whose failures are
// the error_codes case's coded ones, and answers each with that package's
// Query_Error.
use_queries :: proc() {
	database: ^sqlite3.Connection = {}
	if sqlite3.open_v2(":memory:", &database, sqlite3.OPEN_READWRITE | sqlite3.OPEN_CREATE, nil) != .Ok {
		return
	}
	defer if owner.close_connection(database) != .Ok {
		fmt.println("closing the connection failed")
	}
	get_author_by_name_outcome := queries.get_author_by_name(database, queries.Get_Author_By_Name_Params{name = "Ada"})
	defer queries.destroy_result(get_author_by_name_outcome)
	switch outcome in get_author_by_name_outcome {
	case queries.Get_Author_By_Name_Row:
		fmt.println(outcome.id, outcome.name)
	case owner.Reading_Interrupted(queries.Get_Author_By_Name_Row):
		report_failure(outcome.query_error)
	case owner.Query_Error:
		report_failure(outcome)
	}
	list_authors_after_outcome := queries.list_authors_after(database, queries.List_Authors_After_Params{id = 1})
	defer queries.destroy_result(list_authors_after_outcome)
	switch outcome in list_authors_after_outcome {
	case queries.List_Authors_After_Rows:
		fmt.println(len(outcome.rows))
	case owner.Reading_Interrupted(queries.List_Authors_After_Read_So_Far):
		report_failure(outcome.query_error)
	case owner.Query_Error:
		report_failure(outcome)
	}
	rename_author_outcome := queries.rename_author(database, queries.Rename_Author_Params{name = "Ada", id = 1})
	defer queries.destroy_result(rename_author_outcome)
	switch outcome in rename_author_outcome {
	case owner.Executed:
		fmt.println("renamed")
	case owner.Query_Error:
		report_failure(outcome)
	}
}

// report_failure reads a failure of this case's queries, which is the owner's Query_Error.
report_failure :: proc(failure: owner.Query_Error) {
	fmt.println(failure.query_name, failure.failure)
}
