package sqlite_failure_ownership_consumer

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
	find_author_outcome := queries.find_author(database, queries.Find_Author_Params{id = 1, name = "Ada", photo = []u8{1}, rating = 4.5, active = true, nickname = {}})
	defer queries.destroy_result(find_author_outcome)
	switch outcome in find_author_outcome {
	case queries.Find_Author_Row:
		fmt.println(outcome.id, outcome.name)
	case queries.Reading_Interrupted(queries.Find_Author_Row):
		fmt.println(outcome.query_error.query_name, outcome.query_error.failure)
	case queries.Query_Error:
		fmt.println(outcome.query_name, outcome.failure)
	}
	list_author_names_outcome := queries.list_author_names(database)
	defer queries.destroy_result(list_author_names_outcome)
	switch outcome in list_author_names_outcome {
	case queries.List_Author_Names_Rows:
		for row in outcome.rows {
			fmt.println(row.id, row.name, row.nickname)
		}
	case queries.Reading_Interrupted(queries.List_Author_Names_Read_So_Far):
		fmt.println(len(outcome.read_so_far.rows), outcome.read_so_far.unfinished_row, outcome.query_error.failure)
	case queries.Query_Error:
		fmt.println(outcome.query_name, outcome.failure)
	}
	get_author_standing_outcome := queries.get_author_standing(database, queries.Get_Author_Standing_Params{id = 1})
	defer queries.destroy_result(get_author_standing_outcome)
	switch outcome in get_author_standing_outcome {
	case queries.Get_Author_Standing_Row:
		fmt.println(outcome.name, outcome.nickname, outcome.active)
	case queries.Reading_Interrupted(queries.Get_Author_Standing_Row):
		fmt.println(outcome.read_so_far.name, outcome.query_error.failure)
	case queries.Query_Error:
		fmt.println(outcome.query_name, outcome.failure)
	}
}
