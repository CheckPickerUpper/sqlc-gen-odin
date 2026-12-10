package sqlite_vector_consumer

import "core:fmt"
import "core:slice"
import sqlite3 "bindings:sqlite3"
import queries "../generated"

// use_queries passes a complete 384-float payload to the insert and MATCH,
// and reads and frees each query's outcome.
use_queries :: proc() {
	database: ^sqlite3.Connection = {}
	if sqlite3.open_v2(":memory:", &database, sqlite3.OPEN_READWRITE | sqlite3.OPEN_CREATE, nil) != .Ok {
		return
	}
	defer if queries.close_connection(database) != .Ok {
		fmt.println("closing the connection failed")
	}
	components := [384]f32le{0 = 1}
	embedding := slice.to_bytes(components[:])
	insert_outcome := queries.insert_passage_vector(database, queries.Insert_Passage_Vector_Params{
		passage_row_id = i64(1),
		model_revision_text = "model",
		embedding = embedding,
	})
	defer queries.destroy_result(insert_outcome)
	switch outcome in insert_outcome {
	case queries.Executed:
		fmt.println("inserted")
	case queries.Query_Error:
		fmt.println(outcome.query_name, outcome.failure)
	}
	match_outcome := queries.find_passages_by_meaning(database, queries.Find_Passages_By_Meaning_Params{
		query_embedding = embedding,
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
	read_outcome := queries.read_passage_vector(database, queries.Read_Passage_Vector_Params{passage_row_id = i64(1)})
	defer queries.destroy_result(read_outcome)
	switch outcome in read_outcome {
	case queries.Read_Passage_Vector_Row:
		switch bytes in outcome.vector_bytes {
		case []u8:
			fmt.println(len(bytes))
		case nil:
			fmt.println("no vector")
		}
	case queries.Reading_Interrupted(queries.Read_Passage_Vector_Row):
		fmt.println(outcome.query_error.query_name, outcome.query_error.failure)
	case queries.Query_Error:
		fmt.println(outcome.query_name, outcome.failure)
	}
	measurement_outcome := queries.read_measurement(database)
	defer queries.destroy_result(measurement_outcome)
	switch outcome in measurement_outcome {
	case queries.Read_Measurement_Row:
		fmt.println(outcome.embedding)
	case queries.Reading_Interrupted(queries.Read_Measurement_Row):
		fmt.println(outcome.query_error.query_name, outcome.query_error.failure)
	case queries.Query_Error:
		fmt.println(outcome.query_name, outcome.failure)
	}
}
