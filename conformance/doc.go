// Package conformance checks that Rex behaves the same on both targets. It has
// no code of its own, only tests that run the rex command:
//
//   - cases/: small programs with their expected result (cases_test.go)
//   - every export of every stdlib module, imported and used (stdlib_test.go), and
//     called with random and with long arguments (library_test.go, json_test.go,
//     datetime_test.go)
//   - what a target does not have (available_test.go)
//   - the tests inside the stdlib and examples/, on the browser target
//     (rextests_test.go). make test runs them natively.
//   - commands that need more than one program (commands_test.go)
//
// # Cases
//
// A case is a .rex file anywhere under cases/, or a directory with its own
// files when it takes several modules. The entry file of a directory is
// app/src/Main.rex, run from app/, or else src/Main.rex.
//
// The comment block at the top of the entry file says what the case checks and
// what must happen. Text goes on the following lines, indented by three spaces:
//
//	-- Tuples compare element by element.
//	-- expect:
//	--   true
//	--   false
//
//	-- expect:          exact output, and the program must succeed
//	-- rejects:         the message of the compile error contains each of these
//	                    lines. The source line it shows does not count
//	-- shows:           that source line contains this. Goes with rejects:
//	-- marks:           what is underlined there, one line for each error in the order in which
//	                    they are printed. Goes with rejects:
//	-- fails:           the program ends with exit code 1, and prints exactly these lines
//	                    to stderr. Can follow expect:, for output before the failure
//	-- logs:            the same for a program that succeeds
//	-- may log:         lines that can be on stderr too, or not
//	-- warns:           a compiler warning contains each of these lines
//	-- exit: 3          exit code, also in the browser: it runs in Node.js here
//	-- timeout: 4s      how long the program may run (default 10s)
//	-- expect native:   expect: for one target, when they are allowed to differ
//	-- expect browser:  (likewise rejects and fails). Requires differs:
//	-- differs: why     the decision that allows the targets to differ
//
// # Known failures
//
// known_failures.txt lists what does not work yet. An unlisted failure fails
// the suite, and so does a listed case that passes: fixing a defect includes
// removing its lines. Run with -v to see how each listed case fails today.
package conformance
