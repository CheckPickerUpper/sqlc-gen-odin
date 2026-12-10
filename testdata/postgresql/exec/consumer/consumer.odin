package postgresql_exec_consumer

import "core:fmt"
import pq "bindings:odin-postgresql"
import queries "../generated"

// use_queries calls every generated procedure of this case, reads its result
// and frees what that result owns, which is what a caller has to be able to do.
use_queries :: proc() {
	connection := pq.connectdb("")
	defer pq.finish(connection)
	create_author_outcome := queries.create_author(connection, queries.Create_Author_Params{name = "Ursula", rating = 5})
	defer queries.destroy_result(create_author_outcome)
	switch outcome in create_author_outcome {
	case queries.Executed:
		fmt.println("created")
	case queries.Query_Error:
		fmt.println(outcome.query_name, outcome.failure)
	}
}
