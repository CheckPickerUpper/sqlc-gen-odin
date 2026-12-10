package sqlite_runtime_import_consumer

import "core:fmt"
import sqlite3 "bindings:sqlite3"
import owner "cases:sqlite/runtime_owner/generated"
import queries "../generated"

// use_queries calls every generated procedure of this case and one of the
// package whose runtime it uses, and answers a failure from either package
// with the one Query_Error that package declares.
use_queries :: proc() {
	database: ^sqlite3.Connection = {}
	if sqlite3.open_v2(":memory:", &database, sqlite3.OPEN_READWRITE | sqlite3.OPEN_CREATE, nil) != .Ok {
		return
	}
	defer if owner.close_connection(database) != .Ok {
		fmt.println("closing the connection failed")
	}
	get_author_outcome := owner.get_author(database, owner.Get_Author_Params{id = 1})
	defer owner.destroy_result(get_author_outcome)
	switch outcome in get_author_outcome {
	case owner.Get_Author_Row:
		fmt.println(outcome.name)
	case owner.Reading_Interrupted(owner.Get_Author_Row):
		report_failure(outcome.query_error)
	case owner.Query_Error:
		report_failure(outcome)
	}
	get_author_by_name_outcome := queries.get_author_by_name(database, queries.Get_Author_By_Name_Params{name = "Ada"})
	defer queries.destroy_result(get_author_by_name_outcome)
	switch outcome in get_author_by_name_outcome {
	case queries.Get_Author_By_Name_Row:
		fmt.println(outcome.id, outcome.name, outcome.bio)
	case owner.Reading_Interrupted(queries.Get_Author_By_Name_Row):
		report_failure(outcome.query_error)
	case owner.Query_Error:
		report_failure(outcome)
	}
	list_authors_with_bio_outcome := queries.list_authors_with_bio(database)
	defer queries.destroy_result(list_authors_with_bio_outcome)
	switch outcome in list_authors_with_bio_outcome {
	case queries.List_Authors_With_Bio_Rows:
		fmt.println(len(outcome.rows))
	case owner.Reading_Interrupted(queries.List_Authors_With_Bio_Read_So_Far):
		report_failure(outcome.query_error)
	case owner.Query_Error:
		report_failure(outcome)
	}
	rename_author_outcome := queries.rename_author(database, queries.Rename_Author_Params{name = "Ada", bio = "Countess", id = 1})
	defer queries.destroy_result(rename_author_outcome)
	switch outcome in rename_author_outcome {
	case owner.Executed:
		fmt.println("renamed")
	case owner.Query_Error:
		report_failure(outcome)
	}
	delete_author_outcome := queries.delete_author(database, queries.Delete_Author_Params{id = 1})
	defer queries.destroy_result(delete_author_outcome)
	switch outcome in delete_author_outcome {
	case owner.Rows_Affected:
		fmt.println(outcome.count)
	case owner.Query_Error:
		report_failure(outcome)
	}
}

// report_failure reads a failure of either package: both return the owner's Query_Error.
report_failure :: proc(failure: owner.Query_Error) {
	fmt.println(failure.query_name, failure.failure)
}
