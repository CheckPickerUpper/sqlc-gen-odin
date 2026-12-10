package sqlite_execrows_consumer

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
	delete_authors_named_outcome := queries.delete_authors_named(database, queries.Delete_Authors_Named_Params{name = "Ursula"})
	defer queries.destroy_result(delete_authors_named_outcome)
	switch outcome in delete_authors_named_outcome {
	case queries.Rows_Affected:
		fmt.println(outcome.count)
	case queries.Query_Error:
		fmt.println(outcome.query_name, outcome.failure)
	}
}
