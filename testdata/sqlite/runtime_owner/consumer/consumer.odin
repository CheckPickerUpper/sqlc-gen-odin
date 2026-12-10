package sqlite_runtime_owner_consumer

import "core:fmt"
import sqlite3 "bindings:sqlite3"
import queries "../generated"

// use_queries calls every generated procedure of this case, reads its result
// and frees what that result owns, which is what a caller has to be able to do.
use_queries :: proc() {
	database: ^sqlite3.Connection = {}
	if sqlite3.open_v2(":memory:", &database, sqlite3.OPEN_READWRITE | sqlite3.OPEN_CREATE, nil) != .Ok {
		return
	}
	defer if queries.close_connection(database) != .Ok {
		fmt.println("closing the connection failed")
	}
	get_author_outcome := queries.get_author(database, queries.Get_Author_Params{id = 1})
	defer queries.destroy_result(get_author_outcome)
	switch outcome in get_author_outcome {
	case queries.Get_Author_Row:
		fmt.println(outcome.id, outcome.name, outcome.bio)
	case queries.Reading_Interrupted(queries.Get_Author_Row):
		fmt.println(outcome.query_error.query_name, outcome.query_error.failure)
	case queries.Query_Error:
		fmt.println(outcome.query_name, outcome.failure)
	}
	list_authors_outcome := queries.list_authors(database)
	defer queries.destroy_result(list_authors_outcome)
	switch outcome in list_authors_outcome {
	case queries.List_Authors_Rows:
		fmt.println(len(outcome.rows))
	case queries.Reading_Interrupted(queries.List_Authors_Read_So_Far):
		fmt.println(outcome.query_error.query_name, outcome.query_error.failure)
	case queries.Query_Error:
		fmt.println(outcome.query_name, outcome.failure)
	}
	create_author_outcome := queries.create_author(database, queries.Create_Author_Params{name = "Ada", bio = {}})
	defer queries.destroy_result(create_author_outcome)
	switch outcome in create_author_outcome {
	case queries.Executed:
		fmt.println("created")
	case queries.Query_Error:
		fmt.println(outcome.query_name, outcome.failure)
	}
	delete_authors_named_outcome := queries.delete_authors_named(database, queries.Delete_Authors_Named_Params{name = "Ada"})
	defer queries.destroy_result(delete_authors_named_outcome)
	switch outcome in delete_authors_named_outcome {
	case queries.Rows_Affected:
		fmt.println(outcome.count)
	case queries.Query_Error:
		fmt.println(outcome.query_name, outcome.failure)
	}
}
