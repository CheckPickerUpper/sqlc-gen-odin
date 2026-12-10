package postgresql_execrows_consumer

import "core:fmt"
import pq "bindings:odin-postgresql"
import queries "../generated"

// use_queries calls every generated procedure of this case, reads its result
// and frees what that result owns, which is what a caller has to be able to do.
use_queries :: proc() {
	connection := pq.connectdb("")
	defer pq.finish(connection)
	delete_authors_named_outcome := queries.delete_authors_named(connection, queries.Delete_Authors_Named_Params{name = "Ursula"})
	defer queries.destroy_result(delete_authors_named_outcome)
	switch outcome in delete_authors_named_outcome {
	case queries.Rows_Affected:
		fmt.println(outcome.count)
	case queries.Query_Error:
		fmt.println(outcome.query_name, outcome.failure)
	}
}
