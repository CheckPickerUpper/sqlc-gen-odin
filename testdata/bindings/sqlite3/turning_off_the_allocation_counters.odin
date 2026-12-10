// Turning off SQLite's allocation counters before SQLite is first used.
//
// SQLite counts every byte it allocates unless told not to, and it updates
// that count under one mutex the whole process shares. Each thread that holds
// a connection of its own then waits on every other thread's allocations: a
// test run of 672 tests on 32 threads spent 66 seconds in the kernel waiting
// on that mutex while its own code used 12. Nothing in the generated query
// code reads the counters.
//
// `config` is private to this package, so this procedure is the one way a
// program changes the setting, and no caller can turn the counters back on.
package sqlite3

import "core:c"

// turn_off_the_allocation_counters turns SQLite's allocation counters off for
// this process. SQLite takes the setting only before its first use, so a
// program calls it first thing in `main`, before any thread exists.
//
// @returns: `Ok` when they are off, and `Misuse` when something used SQLite
//     first.
@(require_results)
turn_off_the_allocation_counters :: proc() -> Result_Code {
	return config(.Memory_Statistics, c.int(0))
}
