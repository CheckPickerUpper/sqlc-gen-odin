package sqlite_test_only_queries_consumer

import "core:fmt"
import sqlite3 "bindings:sqlite3"
import queries "../generated"

// use_queries calls the one query a normal build holds. The query of
// fixtures_test.sql is generated into a #+test file, so a normal build has
// neither it, its destroyer, nor the helpers only it uses, and nothing here
// may call them.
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
}
