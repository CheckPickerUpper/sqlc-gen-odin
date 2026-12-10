package sqlite_join_name_clash_consumer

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
	list_books_with_authors_outcome := queries.list_books_with_authors(database)
	defer queries.destroy_result(list_books_with_authors_outcome)
	switch outcome in list_books_with_authors_outcome {
	case queries.List_Books_With_Authors_Rows:
		for row in outcome.rows {
			fmt.println(row.authors_id, row.authors_name, row.books_id, row.books_name)
		}
	case queries.Reading_Interrupted(queries.List_Books_With_Authors_Read_So_Far):
		fmt.println(outcome.query_error.query_name, outcome.query_error.failure)
	case queries.Query_Error:
		fmt.println(outcome.query_name, outcome.failure)
	}
}
