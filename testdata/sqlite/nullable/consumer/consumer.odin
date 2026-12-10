package sqlite_nullable_consumer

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
	get_author_bio_outcome := queries.get_author_bio(database, queries.Get_Author_Bio_Params{id = 1})
	defer queries.destroy_result(get_author_bio_outcome)
	switch outcome in get_author_bio_outcome {
	case queries.Get_Author_Bio_Row:
		switch bio in outcome.bio {
		case string:
			fmt.println(outcome.name, bio)
		case nil:
			fmt.println(outcome.name, "has no bio")
		}
		fmt.println(outcome.birth_year)
	case queries.Reading_Interrupted(queries.Get_Author_Bio_Row):
		fmt.println(outcome.query_error.query_name, outcome.query_error.failure)
	case queries.Query_Error:
		fmt.println(outcome.query_name, outcome.failure)
	}
	set_author_bio_outcome := queries.set_author_bio(database, queries.Set_Author_Bio_Params{bio = Maybe(string){}, id = 1})
	defer queries.destroy_result(set_author_bio_outcome)
	switch outcome in set_author_bio_outcome {
	case queries.Executed:
		fmt.println("bio cleared")
	case queries.Query_Error:
		fmt.println(outcome.query_name, outcome.failure)
	}
}
