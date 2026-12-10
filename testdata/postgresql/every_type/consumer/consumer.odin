package postgresql_every_type_consumer

import "core:fmt"
import pq "bindings:odin-postgresql"
import queries "../generated"

// use_queries calls every generated procedure of this case, reads its result
// and frees what that result owns, which is what a caller has to be able to do.
use_queries :: proc() {
	connection := pq.connectdb("")
	defer pq.finish(connection)
	list_samples_outcome := queries.list_samples(connection)
	defer queries.destroy_result(list_samples_outcome)
	switch outcome in list_samples_outcome {
	case queries.List_Samples_Rows:
		for sample in outcome.rows {
			fmt.println(sample)
		}
	case queries.Query_Error:
		fmt.println(outcome.query_name, outcome.failure)
	}
	sample := queries.Insert_Sample_Params{
		small_value = 1,
		integer_value = 2,
		big_value = 3,
		real_value = 4.5,
		double_value = 5.5,
		flag = true,
		label = "label",
		short_label = "short",
		code = "abc",
		payload = []u8{1, 2, 3},
		maybe_small = i16(1),
		maybe_integer = Maybe(i32){},
		maybe_big = i64(3),
		maybe_real = f32(4.5),
		maybe_double = Maybe(f64){},
		maybe_flag = false,
		maybe_label = "maybe",
		maybe_payload = Maybe([]u8){},
	}
	insert_sample_outcome := queries.insert_sample(connection, sample)
	defer queries.destroy_result(insert_sample_outcome)
	switch outcome in insert_sample_outcome {
	case queries.Executed:
		fmt.println("inserted")
	case queries.Query_Error:
		fmt.println(outcome.query_name, outcome.failure)
	}
}
