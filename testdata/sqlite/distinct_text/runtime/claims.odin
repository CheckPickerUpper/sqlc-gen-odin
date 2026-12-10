// The claims of this case that `TestGeneratedQueriesRunAsTheirCasesClaim`
// runs, in one program with every other case's: each claim writes documents
// whose digests are the project's Digest, reads them back through a tracking
// allocator, frees the outcome with destroy_result, and holds only when the
// outcome, printed in full, is the one the claim states and nothing is left
// allocated.
package sqlite_distinct_text_runtime

import "core:fmt"
import "core:mem"
import "core:os"
import claims "../../claims"
import queries "../generated"
import kinds "../kinds"

// DOCUMENTS_TABLE is the schema of this case, which a claim's database starts with.
DOCUMENTS_TABLE :: "CREATE TABLE documents (id INTEGER PRIMARY KEY, digest TEXT NOT NULL, previous_digest TEXT, title TEXT NOT NULL);"

// open_documents opens a tracked run holding this case's table, and adds two
// documents through AddDocument with the claim's allocator: one revised, so
// it has an earlier digest, and one never revised.
@(require_results)
open_documents :: proc() -> claims.Tracked_Run {
	run := claims.open_tracked_run(DOCUMENTS_TABLE, claims.Every_Allocation{}, queries.close_connection)
	allocator := mem.tracking_allocator(run.tracking)
	two_documents := [?]queries.Add_Document_Params {
		{id = 1, digest = kinds.Digest("9f86d0"), previous_digest = kinds.Digest("0b14df"), title = "Harbour ledger"},
		{id = 2, digest = kinds.Digest("9f86d0"), previous_digest = Maybe(kinds.Digest){}, title = "Harbour reading"},
	}
	for params in two_documents {
		added := queries.add_document(run.database, params, allocator)
		switch outcome in added {
		case queries.Executed:
		case queries.Query_Error:
			fmt.eprintln("adding a document failed:", outcome)
			os.exit(100)
		}
		queries.destroy_result(added, allocator)
	}
	return run
}

// get_document_claim reads document 1, whose two digests are present.
@(require_results)
get_document_claim :: proc(claim: string, expected: string) -> claims.Claim_Outcome {
	run := open_documents()
	allocator := mem.tracking_allocator(run.tracking)
	outcome := queries.get_document(run.database, queries.Get_Document_Params{id = 1}, allocator)
	seen := claims.printed(outcome)
	queries.destroy_result(outcome, allocator)
	return claims.close_tracked_run(run, claim, expected, seen)
}

// list_documents_claim reads both documents by their shared digest, one with
// an earlier digest and one without.
@(require_results)
list_documents_claim :: proc(claim: string, expected: string) -> claims.Claim_Outcome {
	run := open_documents()
	allocator := mem.tracking_allocator(run.tracking)
	outcome := queries.list_documents_with_digest(run.database, queries.List_Documents_With_Digest_Params{digest = kinds.Digest("9f86d0")}, allocator)
	seen := claims.printed(outcome)
	queries.destroy_result(outcome, allocator)
	return claims.close_tracked_run(run, claim, expected, seen)
}

// broken_claims runs every claim of this case, prints each one that did not
// hold, and returns how many did not.
@(require_results)
broken_claims :: proc() -> int {
	outcomes := [?]claims.Claim_Outcome {
		get_document_claim(
			"GetDocument reads both digests as the project's Digest, and destroy_result frees them",
			`Get_Document_Row{digest = "9f86d0", previous_digest = "0b14df", title = "Harbour ledger"}`,
		),
		list_documents_claim(
			"ListDocumentsWithDigest, given a Digest, reads each row's digests as the project's Digest, and destroy_result frees them",
			`List_Documents_With_Digest_Rows{rows = [List_Documents_With_Digest_Row{id = 1, digest = "9f86d0", previous_digest = "0b14df"}, List_Documents_With_Digest_Row{id = 2, digest = "9f86d0", previous_digest = nil}]}`,
		),
	}
	return claims.count_broken(outcomes[:])
}
