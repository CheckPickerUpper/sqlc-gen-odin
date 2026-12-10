package sqlite_float32_vector_consumer

import "core:fmt"
import sqlite3 "bindings:sqlite3"
import queries "../generated"

// use_queries writes a four-dimension vector and matches one against it, and
// reads and frees each query's outcome.
use_queries :: proc() {
	database: ^sqlite3.Connection = {}
	if sqlite3.open_v2(":memory:", &database, sqlite3.OPEN_READWRITE | sqlite3.OPEN_CREATE, nil) != .Ok {
		return
	}
	defer if queries.close_connection(database) != .Ok {
		fmt.println("closing the connection failed")
	}
	insert_outcome := queries.insert_passage_vector(database, queries.Insert_Passage_Vector_Params{
		passage_row_id = i64(1),
		model_revision_text = "model",
		embedding = [4]f32{1, 0, 0, 0},
	})
	defer queries.destroy_result(insert_outcome)
	switch outcome in insert_outcome {
	case queries.Executed:
		fmt.println("inserted")
	case queries.Query_Error:
		fmt.println(outcome.query_name, outcome.failure)
	}
	match_outcome := queries.find_passages_by_meaning(database, queries.Find_Passages_By_Meaning_Params{
		query_embedding = [4]f32{0, 1, 0, 0},
		model_revision_text = "model",
		match_limit = 1,
	})
	defer queries.destroy_result(match_outcome)
	switch outcome in match_outcome {
	case queries.Find_Passages_By_Meaning_Rows:
		for row in outcome.rows {
			fmt.println(row.passage_row_id, row.distance)
		}
	case queries.Reading_Interrupted(queries.Find_Passages_By_Meaning_Read_So_Far):
		fmt.println(outcome.query_error.query_name, outcome.query_error.failure)
	case queries.Query_Error:
		fmt.println(outcome.query_name, outcome.failure)
	}
}
