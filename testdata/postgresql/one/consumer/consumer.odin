package postgresql_one_consumer

import "core:fmt"
import pq "bindings:odin-postgresql"
import queries "../generated"

// use_queries calls every generated procedure of this case, reads its result
// and frees what that result owns, which is what a caller has to be able to do.
use_queries :: proc() {
	connection := pq.connectdb("")
	defer pq.finish(connection)
	get_author_outcome := queries.get_author(connection, queries.Get_Author_Params{id = 1})
	defer queries.destroy_result(get_author_outcome)
	switch outcome in get_author_outcome {
	case queries.Get_Author_Row:
		fmt.println(outcome.id, outcome.name, outcome.age)
	case queries.Query_Error:
		fmt.println(outcome.query_name, outcome.failure)
	}
}
