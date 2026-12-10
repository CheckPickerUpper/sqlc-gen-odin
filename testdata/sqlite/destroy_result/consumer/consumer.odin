package sqlite_destroy_result_consumer

import "core:fmt"
import sqlite3 "bindings:sqlite3"
import queries "../generated"

// use_queries frees two outcomes of different types through the one
// destroy_result group, and keeps only the failure of the third, freeing it
// with destroy_query_error, so that query's own destroyer is a member of the
// group nothing calls.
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
		fmt.println(outcome.id, outcome.name)
	case queries.Reading_Interrupted(queries.Get_Author_Row):
		fmt.println(outcome.query_error.query_name, outcome.query_error.failure)
	case queries.Query_Error:
		fmt.println(outcome.query_name, outcome.failure)
	}
	list_authors_outcome := queries.list_authors(database)
	defer queries.destroy_result(list_authors_outcome)
	switch outcome in list_authors_outcome {
	case queries.List_Authors_Rows:
		for author in outcome.rows {
			fmt.println(author.id, author.name)
		}
	case queries.Reading_Interrupted(queries.List_Authors_Read_So_Far):
		fmt.println(outcome.query_error.query_name, outcome.query_error.failure)
	case queries.Query_Error:
		fmt.println(outcome.query_name, outcome.failure)
	}
	switch outcome in queries.delete_author(database, queries.Delete_Author_Params{id = 1}) {
	case queries.Executed:
		fmt.println("deleted")
	case queries.Query_Error:
		defer queries.destroy_query_error(outcome)
		fmt.println(outcome.query_name, outcome.failure)
	}
}
