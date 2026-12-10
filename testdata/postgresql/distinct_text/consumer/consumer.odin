package postgresql_distinct_text_consumer

import "core:fmt"
import pq "bindings:odin-postgresql"
import queries "../generated"
import kinds "../kinds"

// use_queries calls every generated procedure of this case, writes and reads
// each declared column as the project's Digest, and frees what each result
// owns, which is what a caller has to be able to do.
use_queries :: proc() {
	connection := pq.connectdb("")
	defer pq.finish(connection)
	add_document_outcome := queries.add_document(connection, queries.Add_Document_Params{digest = kinds.Digest("9f86d0"), previous_digest = Maybe(kinds.Digest){}, title = "Harbour ledger"})
	defer queries.destroy_result(add_document_outcome)
	switch outcome in add_document_outcome {
	case queries.Executed:
		fmt.println("document added")
	case queries.Query_Error:
		print_query_name(outcome.query_name)
	}
	get_document_outcome := queries.get_document(connection, queries.Get_Document_Params{id = 1})
	defer queries.destroy_result(get_document_outcome)
	switch outcome in get_document_outcome {
	case queries.Get_Document_Row:
		print_digest(outcome.digest)
		switch previous in outcome.previous_digest {
		case kinds.Digest:
			print_digest(previous)
		case nil:
			fmt.println(outcome.title, "has no earlier version")
		}
	case queries.Query_Error:
		fmt.println(outcome.query_name, outcome.failure)
	}
	list_outcome := queries.list_documents_with_digest(connection, queries.List_Documents_With_Digest_Params{digest = kinds.Digest("9f86d0")})
	defer queries.destroy_result(list_outcome)
	switch outcome in list_outcome {
	case queries.List_Documents_With_Digest_Rows:
		for row in outcome.rows {
			fmt.println(row.id)
			print_digest(row.digest)
		}
	case queries.Query_Error:
		fmt.println(outcome.query_name, outcome.failure)
	}
}

// print_digest takes only the project's Digest, so a row field that came
// back as a bare string would not compile here.
print_digest :: proc(digest: kinds.Digest) {
	fmt.println(string(digest))
}

// print_query_name takes only the project's Query_Name, so a Query_Error
// whose query_name came back as a bare string would not compile here.
print_query_name :: proc(query_name: kinds.Query_Name) {
	fmt.println(string(query_name))
}
