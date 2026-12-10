package sqlite_every_type_consumer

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
	list_samples_outcome := queries.list_samples(database)
	defer queries.destroy_result(list_samples_outcome)
	switch outcome in list_samples_outcome {
	case queries.List_Samples_Rows:
		for sample in outcome.rows {
			fmt.println(sample)
		}
	case queries.Reading_Interrupted(queries.List_Samples_Read_So_Far):
		fmt.println(outcome.query_error.query_name, outcome.query_error.failure)
	case queries.Query_Error:
		fmt.println(outcome.query_name, outcome.failure)
	}
	sample := queries.Insert_Sample_Params{
		whole = 1,
		big_whole = 2,
		fraction = 3.5,
		precise = 4.5,
		flag = true,
		label = "label",
		short_label = "short",
		payload = []u8{1, 2, 3},
		maybe_whole = i64(5),
		maybe_fraction = Maybe(f64){},
		maybe_flag = false,
		maybe_label = "maybe",
		maybe_payload = Maybe([]u8){},
	}
	insert_sample_outcome := queries.insert_sample(database, sample)
	defer queries.destroy_result(insert_sample_outcome)
	switch outcome in insert_sample_outcome {
	case queries.Executed:
		fmt.println("inserted")
	case queries.Query_Error:
		fmt.println(outcome.query_name, outcome.failure)
	}
}
