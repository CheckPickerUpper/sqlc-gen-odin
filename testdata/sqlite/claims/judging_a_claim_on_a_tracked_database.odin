// What every case's runtime claims share: a scratch in-memory database whose
// queries allocate through a tracking allocator that can refuse, and the
// judge that holds a claim only when its outcome, printed in full, is the one
// it states and nothing is left allocated.
package sqlite_claims

import "base:runtime"
import "core:fmt"
import "core:mem"
import "core:os"
import sqlite3 "bindings:sqlite3"

// Claim_Held is a claim whose query returned what it states and left nothing allocated.
Claim_Held :: struct #all_or_none {}

// Claim_Broken is a claim that did not hold, and what was seen instead.
Claim_Broken :: struct #all_or_none {
	claim: string,
	seen: string,
}

// Claim_Outcome is whether one claim held.
Claim_Outcome :: union #no_nil {
	Claim_Held,
	Claim_Broken,
}

// Refusing_Allocator passes allocations to the heap until it has passed
// allocations_left of them, then refuses every later one with Out_Of_Memory,
// so a claim can make a query's Nth copy fail.
@(private)
Refusing_Allocator :: struct #all_or_none {
	allocations_left: int,
}

// refusing_allocator_procedure is Refusing_Allocator's allocator procedure.
@(private)
refusing_allocator_procedure : mem.Allocator_Proc : proc(allocator_data: rawptr, mode: mem.Allocator_Mode, size, alignment: int, old_memory: rawptr, old_size: int, location := #caller_location) -> ([]u8, mem.Allocator_Error) {
	refusing := (^Refusing_Allocator)(allocator_data)
	switch mode {
	case .Alloc, .Alloc_Non_Zeroed, .Resize, .Resize_Non_Zeroed:
		if refusing.allocations_left == 0 {
			return {}, .Out_Of_Memory
		}
		refusing^ = Refusing_Allocator{allocations_left = refusing.allocations_left - 1}
	case .Free, .Free_All, .Query_Features, .Query_Info:
	}
	return runtime.heap_allocator_proc(nil, mode, size, alignment, old_memory, old_size, location)
}

// Allocations_Allowed is how many allocations a claim's query may make.
Allocations_Allowed :: union #no_nil {
	Every_Allocation,
	First_Allocations,
}

// Every_Allocation is a query whose allocations all succeed.
Every_Allocation :: struct #all_or_none {}

// First_Allocations is a query whose allocations succeed up to count, and
// fail after it.
First_Allocations :: struct #all_or_none {
	count: int,
}

// Close_Connection is a case's generated close_connection, which finalizes
// the statements its runtime kept for the database before closing it.
Close_Connection :: #type proc(database: ^sqlite3.Connection) -> sqlite3.Result_Code

// Tracked_Run is a scratch in-memory database, the tracking allocator a
// claim gives its query, and the case's close_connection that ends it.
Tracked_Run :: struct #all_or_none {
	database: ^sqlite3.Connection,
	refusing: ^Refusing_Allocator,
	tracking: ^mem.Tracking_Allocator,
	close_connection: Close_Connection,
}

// open_tracked_run opens an in-memory database, runs the claim's setup SQL on
// it, and makes a tracking allocator over an allocator that refuses what the
// claim says it refuses.
@(require_results)
open_tracked_run :: proc(setup: cstring, allowed: Allocations_Allowed, close_connection: Close_Connection) -> Tracked_Run {
	allocations_left := max(int)
	switch limit in allowed {
	case Every_Allocation:
	case First_Allocations:
		allocations_left = limit.count
	}
	refusing := new_clone(Refusing_Allocator{allocations_left = allocations_left}, runtime.heap_allocator())
	tracking := new_clone(mem.Tracking_Allocator{}, runtime.heap_allocator())
	mem.tracking_allocator_init(tracking, mem.Allocator{procedure = refusing_allocator_procedure, data = refusing}, runtime.heap_allocator())
	database: ^sqlite3.Connection = {}
	if result_code := sqlite3.open_v2(":memory:", &database, sqlite3.OPEN_READWRITE | sqlite3.OPEN_CREATE, nil); result_code != .Ok {
		fmt.eprintln("opening an in-memory database failed:", result_code)
		os.exit(100)
	}
	if result_code := sqlite3.exec(database, setup, nil, nil, nil); result_code != .Ok {
		fmt.eprintln("setting up the database failed:", result_code, sqlite3.errmsg(database))
		os.exit(100)
	}
	return Tracked_Run{database = database, refusing = refusing, tracking = tracking, close_connection = close_connection}
}

// close_tracked_run closes the database and judges the claim: it holds when
// the outcome printed as expected and the query left nothing allocated.
@(require_results)
close_tracked_run :: proc(run: Tracked_Run, claim: string, expected: string, seen: string) -> Claim_Outcome {
	_ = run.close_connection(run.database)
	defer free(run.refusing, runtime.heap_allocator())
	defer free(run.tracking, runtime.heap_allocator())
	defer mem.tracking_allocator_destroy(run.tracking)
	broken := ""
	if seen != expected {
		broken = fmt.aprintf("the outcome was\n\t%s\nnot\n\t%s\n", seen, expected, allocator = runtime.heap_allocator())
	}
	if len(run.tracking.allocation_map) > 0 {
		broken = fmt.aprintf("%s%d allocation(s) were left after destroy_result:", broken, len(run.tracking.allocation_map), allocator = runtime.heap_allocator())
		for _, entry in run.tracking.allocation_map {
			broken = fmt.aprintf("%s %d bytes at %s:%d", broken, entry.size, entry.location.procedure, entry.location.line, allocator = runtime.heap_allocator())
		}
	}
	if broken == "" {
		return Claim_Held{}
	}
	return Claim_Broken{claim = claim, seen = broken}
}

// printed is a value as `%v` prints it, the form each claim's expectation is written in.
@(require_results)
printed :: proc(value: $T) -> string {
	return fmt.aprintf("%v", value, allocator = runtime.heap_allocator())
}

// count_broken prints each claim that did not hold and returns how many did not.
@(require_results)
count_broken :: proc(outcomes: []Claim_Outcome) -> int {
	broken := 0
	for outcome in outcomes {
		switch claim in outcome {
		case Claim_Held:
		case Claim_Broken:
			fmt.eprintfln("%s: %s", claim.claim, claim.seen)
			broken += 1
		}
	}
	return broken
}
