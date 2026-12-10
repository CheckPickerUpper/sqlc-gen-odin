// The claims of this case that `TestGeneratedQueriesRunAsTheirCasesClaim`
// runs, in one program with every other case's: each claim calls a generated
// query of this case on a scratch in-memory database through a tracking
// allocator, frees the outcome with destroy_result, and holds only when the
// outcome, printed in full, is the one the claim states and nothing is left
// allocated.
package sqlite_failure_ownership_runtime

import "core:mem"
import claims "../../claims"
import queries "../generated"

// AUTHORS_TABLE is the schema of this case, which a claim's database starts with.
AUTHORS_TABLE :: "CREATE TABLE authors (id INTEGER PRIMARY KEY, name TEXT NOT NULL, photo BLOB NOT NULL, rating REAL NOT NULL, active BOOLEAN NOT NULL, nickname TEXT);"

// find_author_claim runs FindAuthor on a database with no authors table.
@(require_results)
find_author_claim :: proc(claim: string, params: queries.Find_Author_Params, expected: string) -> claims.Claim_Outcome {
	run := claims.open_tracked_run("", claims.Every_Allocation{}, queries.close_connection)
	allocator := mem.tracking_allocator(run.tracking)
	outcome := queries.find_author(run.database, params, allocator)
	seen := claims.printed(outcome)
	queries.destroy_result(outcome, allocator)
	return claims.close_tracked_run(run, claim, expected, seen)
}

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

// prepare_empty_sql_claim prepares SQL that holds no statement, as a query
// run for its effect, then ends the run as a generated query does. SQLite
// compiles such SQL to nothing and leaves the statement slot NULL.
@(require_results)
prepare_empty_sql_claim :: proc(claim: string, expected: string) -> claims.Claim_Outcome {
	run := claims.open_tracked_run("", claims.Every_Allocation{}, queries.close_connection)
	allocator := mem.tracking_allocator(run.tracking)
	runner := queries.prepare_statement(run.database, "", .Command, 0, allocator)
	seen := claims.printed(runner.state)
	switch state in runner.state {
	case queries.Statement_Ready:
	case queries.Statement_Failed:
		queries.destroy_query_error(queries.Query_Error{query_name = "", failure = state.failure}, allocator)
	case queries.Statement_Not_Prepared:
		queries.destroy_query_error(queries.Query_Error{query_name = "", failure = state.failure}, allocator)
	}
	queries.release_statement(&runner)
	return claims.close_tracked_run(run, claim, expected, seen)
}

// TWO_AUTHORS is two authors ListAuthorNames reads both of.
TWO_AUTHORS :: AUTHORS_TABLE + "INSERT INTO authors VALUES (1, 'Ada', x'01', 4.5, 1, 'Countess'), (2, 'Bea', x'02', 3.5, 0, 'B');"

// PREPARE_FAILED is FindAuthor's outcome on a database with no authors table.
PREPARE_FAILED :: `Query_Error{query_name = "FindAuthor", failure = Sqlite_Error{operation = Preparing_Statement{}, result_code = "Error", extended_result_code = "Error", message = "no such table: authors"}}`

// broken_claims runs every claim of this case, prints each one that did not
// hold, and returns how many did not.
@(require_results)
broken_claims :: proc() -> int {
	outcomes := [?]claims.Claim_Outcome {
		find_author_claim(
			"FindAuthor, given every parameter, on a database without its table returns SQLite's prepare failure and frees it",
			queries.Find_Author_Params{id = 1, name = "Ada", photo = []u8{1, 2}, rating = 4.5, active = true, nickname = "Countess"},
			PREPARE_FAILED,
		),
		find_author_claim(
			"FindAuthor, given empty text, an empty blob and no nickname, on a database without its table returns SQLite's prepare failure and frees it",
			queries.Find_Author_Params{id = 1, name = "", photo = []u8{}, rating = 0, active = false, nickname = {}},
			PREPARE_FAILED,
		),
		prepare_empty_sql_claim(
			"Preparing SQL that holds no statement returns the prepare failure, steps nothing, and frees it",
			`Statement_Not_Prepared{failure = Sqlite_Error{operation = Preparing_Statement{}, result_code = "Ok", extended_result_code = "Ok", message = "not an error"}}`,
		),
		list_author_names_claim(
			"ListAuthorNames keeps the row it read before a row whose name is a blob, and that row's id, names the name column as the one that failed, and frees both",
			AUTHORS_TABLE + "INSERT INTO authors VALUES (1, 'Ada', x'01', 4.5, 1, 'Countess'), (2, x'00', x'02', 3.5, 0, 'B');",
			claims.Every_Allocation{},
			`Reading_Interrupted($Reading=List_Author_Names_Read_So_Far){read_so_far = List_Author_Names_Read_So_Far{rows = [List_Author_Names_Row{id = 1, name = "Ada", nickname = "Countess"}], unfinished_row = List_Author_Names_Row{id = 2, name = "", nickname = nil}}, query_error = Query_Error{query_name = "ListAuthorNames", failure = Column_Storage_Mismatch{column_name = "name", odin_type = "string", received = "Blob"}}, failed_column = Column_Failed{column_name = "name", column_number = 1}}`,
		),
		list_author_names_claim(
			"ListAuthorNames keeps the row it read when copying the next row's name is refused, and frees it",
			TWO_AUTHORS,
			claims.First_Allocations{count = 3},
			`Reading_Interrupted($Reading=List_Author_Names_Read_So_Far){read_so_far = List_Author_Names_Read_So_Far{rows = [List_Author_Names_Row{id = 1, name = "Ada", nickname = "Countess"}], unfinished_row = List_Author_Names_Row{id = 2, name = "", nickname = nil}}, query_error = Query_Error{query_name = "ListAuthorNames", failure = Allocation_Failure{allocator_error = "Out_Of_Memory"}}, failed_column = Column_Failed{column_name = "name", column_number = 1}}`,
		),
		list_author_names_claim(
			"ListAuthorNames keeps the whole row it could not append, and frees it",
			TWO_AUTHORS,
			claims.First_Allocations{count = 2},
			`Reading_Interrupted($Reading=List_Author_Names_Read_So_Far){read_so_far = List_Author_Names_Read_So_Far{rows = [], unfinished_row = List_Author_Names_Row{id = 1, name = "Ada", nickname = "Countess"}}, query_error = Query_Error{query_name = "ListAuthorNames", failure = Allocation_Failure{allocator_error = "Out_Of_Memory"}}, failed_column = No_Column_Failed{}}`,
		),
		get_author_standing_claim(
			"GetAuthorStanding keeps the name and nickname it read before an active flag of 2, and frees them",
			AUTHORS_TABLE + "INSERT INTO authors VALUES (1, 'Ada', x'01', 4.5, 2, 'Countess');",
			claims.Every_Allocation{},
			`Reading_Interrupted($Reading=Get_Author_Standing_Row){read_so_far = Get_Author_Standing_Row{name = "Ada", nickname = "Countess", active = false}, query_error = Query_Error{query_name = "GetAuthorStanding", failure = Column_Integer_Unreadable{column_name = "active", odin_type = "bool", value = 2}}, failed_column = Column_Failed{column_name = "active", column_number = 2}}`,
		),
		get_author_standing_claim(
			"GetAuthorStanding keeps the name it read when copying the nickname is refused, and frees it",
			AUTHORS_TABLE + "INSERT INTO authors VALUES (1, 'Ada', x'01', 4.5, 1, 'Countess');",
			claims.First_Allocations{count = 1},
			`Reading_Interrupted($Reading=Get_Author_Standing_Row){read_so_far = Get_Author_Standing_Row{name = "Ada", nickname = nil, active = false}, query_error = Query_Error{query_name = "GetAuthorStanding", failure = Allocation_Failure{allocator_error = "Out_Of_Memory"}}, failed_column = Column_Failed{column_name = "nickname", column_number = 1}}`,
		),
	}
	return claims.count_broken(outcomes[:])
}
