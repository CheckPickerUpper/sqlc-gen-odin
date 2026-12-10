package postgresql_many_consumer

import "core:fmt"
import pq "bindings:odin-postgresql"
import queries "../generated"

// use_queries calls every generated procedure of this case, reads its result
// and frees what that result owns, which is what a caller has to be able to do.
use_queries :: proc() {
	connection := pq.connectdb("")
	defer pq.finish(connection)
	list_authors_outcome := queries.list_authors(connection)
	defer queries.destroy_result(list_authors_outcome)
	switch outcome in list_authors_outcome {
	case queries.List_Authors_Rows:
		for author in outcome.rows {
			fmt.println(author.id, author.name)
		}
	case queries.Query_Error:
		fmt.println(outcome.query_name, outcome.failure)
	}
}
