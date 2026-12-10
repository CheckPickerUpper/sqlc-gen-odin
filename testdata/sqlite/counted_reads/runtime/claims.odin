// The claims of this case that `TestGeneratedQueriesRunAsTheirCasesClaim`
// runs, in one program with every other case's: each claim calls a generated
// query of this case, whose block sets `interrupted_reads: count_rows`, on a
// scratch in-memory database through a tracking allocator, frees the outcome
// with destroy_result, and holds only when the outcome, printed in full, is
// the one the claim states and nothing is left allocated.
package sqlite_counted_reads_runtime

import "core:mem"
import claims "../../claims"
import queries "../generated"

// AUTHORS_TABLE is the schema of this case, which a claim's database starts with.
AUTHORS_TABLE :: "CREATE TABLE authors (id INTEGER PRIMARY KEY, name TEXT NOT NULL, active BOOLEAN NOT NULL, nickname TEXT, score INTEGER NOT NULL DEFAULT 0);"

// list_author_names_claim runs ListAuthorNames on the rows setup inserts.
@(require_results)
list_author_names_claim :: proc(claim: string, setup: cstring, allowed: claims.Allocations_Allowed, expected: string) -> claims.Claim_Outcome {
	run := claims.open_tracked_run(setup, allowed, queries.close_connection)
	allocator := mem.tracking_allocator(run.tracking)
	outcome := queries.list_author_names(run.database, allocator)
	seen := claims.printed(outcome)
	queries.destroy_result(outcome, allocator)
	return claims.close_tracked_run(run, claim, expected, seen)
}

// get_author_standing_claim runs GetAuthorStanding for author 1 on the rows setup inserts.
@(require_results)
get_author_standing_claim :: proc(claim: string, setup: cstring, allowed: claims.Allocations_Allowed, expected: string) -> claims.Claim_Outcome {
	run := claims.open_tracked_run(setup, allowed, queries.close_connection)
	allocator := mem.tracking_allocator(run.tracking)
	outcome := queries.get_author_standing(run.database, queries.Get_Author_Standing_Params{id = 1}, allocator)
	seen := claims.printed(outcome)
	queries.destroy_result(outcome, allocator)
	return claims.close_tracked_run(run, claim, expected, seen)
}

// list_author_magnitudes_claim runs ListAuthorMagnitudes on the rows setup inserts.
@(require_results)
list_author_magnitudes_claim :: proc(claim: string, setup: cstring, expected: string) -> claims.Claim_Outcome {
	run := claims.open_tracked_run(setup, claims.Every_Allocation{}, queries.close_connection)
	allocator := mem.tracking_allocator(run.tracking)
	outcome := queries.list_author_magnitudes(run.database, allocator)
	seen := claims.printed(outcome)
	queries.destroy_result(outcome, allocator)
	return claims.close_tracked_run(run, claim, expected, seen)
}

// TWO_AUTHORS is two authors ListAuthorNames reads both of.
TWO_AUTHORS :: AUTHORS_TABLE + "INSERT INTO authors (id, name, active, nickname) VALUES (1, 'Ada', 1, 'Countess'), (2, 'Bea', 0, 'B');"

// broken_claims runs every claim of this case, prints each one that did not
// hold, and returns how many did not.
@(require_results)
broken_claims :: proc() -> int {
	outcomes := [?]claims.Claim_Outcome {
		list_author_names_claim(
			"ListAuthorNames, stopped by a third row whose name is a blob, frees the two rows it finished and counts them",
			TWO_AUTHORS + "INSERT INTO authors (id, name, active, nickname) VALUES (3, x'00', 1, 'C');",
			claims.Every_Allocation{},
			`Query_Error{query_name = "ListAuthorNames", failure = Read_Stopped{stopped_by = Column_Storage_Mismatch{column_name = "name", odin_type = "string", received = "Blob"}, rows_completed = 2, failed_column = Column_Failed{column_name = "name", column_number = 1}}}`,
		),
		list_author_names_claim(
			"ListAuthorNames, refused the append of its first row, frees that row and names no column",
			TWO_AUTHORS,
			claims.First_Allocations{count = 2},
			`Query_Error{query_name = "ListAuthorNames", failure = Read_Stopped{stopped_by = Allocation_Failure{allocator_error = "Out_Of_Memory"}, rows_completed = 0, failed_column = No_Column_Failed{}}}`,
		),
		list_author_magnitudes_claim(
			"ListAuthorMagnitudes, stopped by SQLite failing the third step, frees the two rows it finished, counts them and frees SQLite's message",
			TWO_AUTHORS + "INSERT INTO authors (id, name, active, nickname, score) VALUES (3, 'Cy', 1, 'C', -9223372036854775808);",
			`Query_Error{query_name = "ListAuthorMagnitudes", failure = Read_Stopped{stopped_by = Sqlite_Error{operation = Stepping_Statement{}, result_code = "Error", extended_result_code = "Error", message = "integer overflow"}, rows_completed = 2, failed_column = No_Column_Failed{}}}`,
		),
		get_author_standing_claim(
			"GetAuthorStanding, stopped by a nickname stored as a blob, frees the name it read and names the nickname column",
			AUTHORS_TABLE + "INSERT INTO authors (id, name, active, nickname) VALUES (1, 'Ada', 1, x'00');",
			claims.Every_Allocation{},
			`Query_Error{query_name = "GetAuthorStanding", failure = Read_Stopped{stopped_by = Column_Storage_Mismatch{column_name = "nickname", odin_type = "string", received = "Blob"}, rows_completed = 0, failed_column = Column_Failed{column_name = "nickname", column_number = 1}}}`,
		),
		get_author_standing_claim(
			"GetAuthorStanding, refused the copy of its nickname, frees the name it read and names the nickname column",
			AUTHORS_TABLE + "INSERT INTO authors (id, name, active, nickname) VALUES (1, 'Ada', 1, 'Countess');",
			claims.First_Allocations{count = 1},
			`Query_Error{query_name = "GetAuthorStanding", failure = Read_Stopped{stopped_by = Allocation_Failure{allocator_error = "Out_Of_Memory"}, rows_completed = 0, failed_column = Column_Failed{column_name = "nickname", column_number = 1}}}`,
		),
		get_author_standing_claim(
			"GetAuthorStanding reads its row and frees it",
			AUTHORS_TABLE + "INSERT INTO authors (id, name, active, nickname) VALUES (1, 'Ada', 1, 'Countess');",
			claims.Every_Allocation{},
			`Get_Author_Standing_Row{name = "Ada", nickname = "Countess", active = true}`,
		),
	}
	return claims.count_broken(outcomes[:])
}
