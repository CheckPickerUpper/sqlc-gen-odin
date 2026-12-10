package postgresql_enum_consumer

import "core:fmt"
import pq "bindings:odin-postgresql"
import queries "../generated"

// use_queries calls every generated procedure of this case, reads its result
// and frees what that result owns, which is what a caller has to be able to do.
use_queries :: proc() {
	connection := pq.connectdb("")
	defer pq.finish(connection)
	list_books_by_status_outcome := queries.list_books_by_status(connection, queries.List_Books_By_Status_Params{status = .In_Review})
	defer queries.destroy_result(list_books_by_status_outcome)
	switch outcome in list_books_by_status_outcome {
	case queries.List_Books_By_Status_Rows:
		for book in outcome.rows {
			fmt.println(book.id, book.title, queries.BOOK_STATUS_TEXT[book.status], book.previous_status)
		}
	case queries.Query_Error:
		fmt.println(outcome.query_name, outcome.failure)
	}
	set_book_status_outcome := queries.set_book_status(connection, queries.Set_Book_Status_Params{status = .Published, previous_status = queries.Book_Status.In_Review, id = 1})
	defer queries.destroy_result(set_book_status_outcome)
	switch outcome in set_book_status_outcome {
	case queries.Executed:
		fmt.println("published")
	case queries.Query_Error:
		fmt.println(outcome.query_name, outcome.failure)
	}
}
