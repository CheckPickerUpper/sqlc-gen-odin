package sqlite_exec_consumer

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
	create_author_outcome := queries.create_author(database, queries.Create_Author_Params{name = "Ursula", rating = 5})
	defer queries.destroy_result(create_author_outcome)
	switch outcome in create_author_outcome {
	case queries.Executed:
		fmt.println("created")
	case queries.Query_Error:
		fmt.println(outcome.query_name, outcome.failure)
	}
}
