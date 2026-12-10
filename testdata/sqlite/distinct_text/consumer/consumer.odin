package sqlite_distinct_text_consumer

import "core:fmt"
import sqlite3 "bindings:sqlite3"
import queries "../generated"
import kinds "../kinds"

// use_queries calls every generated procedure of this case, writes and reads
// each declared column as the project's Digest, and frees what each result
// owns, which is what a caller has to be able to do.
use_queries :: proc() {
	database: ^sqlite3.Connection = {}
	if sqlite3.open_v2(":memory:", &database, sqlite3.OPEN_READWRITE | sqlite3.OPEN_CREATE, nil) != .Ok {
		return
	}
	defer if queries.close_connection(database) != .Ok {
		fmt.println("closing the connection failed")
	}
	add_document_outcome := queries.add_document(database, queries.Add_Document_Params{id = 1, digest = kinds.Digest("9f86d0"), previous_digest = Maybe(kinds.Digest){}, title = "Harbour ledger"})
	defer queries.destroy_result(add_document_outcome)
	switch outcome in add_document_outcome {
	case queries.Executed:
		fmt.println("document added")
	case queries.Query_Error:
		print_query_name(outcome.query_name)
	}
	get_document_outcome := queries.get_document(database, queries.Get_Document_Params{id = 1})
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
	case queries.Reading_Interrupted(queries.Get_Document_Row):
		fmt.println(outcome.query_error.query_name, outcome.query_error.failure)
	case queries.Query_Error:
		fmt.println(outcome.query_name, outcome.failure)
	}
	list_outcome := queries.list_documents_with_digest(database, queries.List_Documents_With_Digest_Params{digest = kinds.Digest("9f86d0")})
	defer queries.destroy_result(list_outcome)
	switch outcome in list_outcome {
	case queries.List_Documents_With_Digest_Rows:
		for row in outcome.rows {
			fmt.println(row.id)
			print_digest(row.digest)
		}
	case queries.Reading_Interrupted(queries.List_Documents_With_Digest_Read_So_Far):
		fmt.println(outcome.query_error.query_name, outcome.query_error.failure)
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
