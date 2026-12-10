package postgresql_join_name_clash_consumer

import "core:fmt"
import pq "bindings:odin-postgresql"
import queries "../generated"

// use_queries calls every generated procedure of this case, reads its result
// and frees what that result owns, which is what a caller has to be able to do.
use_queries :: proc() {
	connection := pq.connectdb("")
	defer pq.finish(connection)
	list_books_with_authors_outcome := queries.list_books_with_authors(connection)
	defer queries.destroy_result(list_books_with_authors_outcome)
	switch outcome in list_books_with_authors_outcome {
	case queries.List_Books_With_Authors_Rows:
		for row in outcome.rows {
			fmt.println(row.authors_id, row.authors_name, row.books_id, row.books_name)
		}
	case queries.Query_Error:
		fmt.println(outcome.query_name, outcome.failure)
	}
}
