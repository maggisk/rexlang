package codegen

import (
	"embed"
	"io/fs"
	"strings"
)

// goRuntime has the part of the runtime that runs actors, and the package who that it needs.
//
//go:embed goruntime/actors.go goruntime/who/*.go goruntime/who/*.s
var goRuntime embed.FS

// RuntimeFiles returns the files that are the same in every native program, by name.
func RuntimeFiles() map[string]string {
	files := map[string]string{"runtime.go": runtimeSource}
	err := fs.WalkDir(goRuntime, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasSuffix(path, "_test.go") {
			return err
		}
		text, err := goRuntime.ReadFile(path)
		files[strings.TrimPrefix(path, "goruntime/")] = strings.TrimPrefix(string(text), "//go:build ignore\n\n")
		return err
	})
	if err != nil {
		panic(err) // the files are part of this package
	}
	return files
}

// runtimeSource provides types and helpers that companion files and generated code both depend on.
const runtimeSource = `package main

import (
	rexfmt "fmt"
	rexmath "math"
	rexos "os"
	rexdebug "runtime/debug"
	rexstrconv "strconv"
	rexstrings "strings"
)

// ---------------------------------------------------------------------------
// List
// ---------------------------------------------------------------------------

type RexList struct {
	Head any
	Tail *RexList
}

// rexList returns a value as a list. A companion file can have left out an empty one, as in a
// struct of which it does not set a field.
func rexList(v any) *RexList {
	if v == nil {
		return nil
	}
	return v.(*RexList)
}

// rexListOf returns a list of some values, see mostNested.
func rexListOf(items []any) *RexList {
	var list *RexList
	for i := len(items) - 1; i >= 0; i-- {
		list = &RexList{Head: items[i], Tail: list}
	}
	return list
}

// rexArgs returns the arguments of the program, for main.
func rexArgs() *RexList {
	var args *RexList
	for i := len(rexos.Args) - 1; i > 0; i-- {
		args = &RexList{Head: rexos.Args[i], Tail: args}
	}
	return args
}

// ---------------------------------------------------------------------------
// Tuples
// ---------------------------------------------------------------------------

type Tuple2 struct{ F0, F1 any }
type Tuple3 struct{ F0, F1, F2 any }
type Tuple4 struct{ F0, F1, F2, F3 any }

// rexIs reports whether a value is of a type.
func rexIs[T any](value any) bool {
	_, ok := value.(T)
	return ok
}

// ---------------------------------------------------------------------------
// Numbers
// ---------------------------------------------------------------------------

// A function of a Rex program becomes rex_name, so names without that underscore
// cannot clash with one.

// rexNumber returns a number, which is no constant for Go then (see notConstant).
func rexNumber[T int64 | float64](n T) T { return n }

// rexDiv and rexMod divide Ints. They look for zero themselves, because Go's own panic does not say
// which of the two it was, or that it comes from a Rex program. Go leaves out its own check then.
func rexDiv(a, b int64, at string) int64 {
	if b == 0 {
		rexByZero("division", at)
	}
	return a / b
}

func rexMod(a, b int64, at string) int64 {
	if b == 0 {
		rexByZero("modulo", at)
	}
	return a % b
}

// rexNum is arithmetic on a type that the code does not know. It is the dictionary of the
// trait Num.
type rexNum interface {
	add(a, b any) any
	sub(a, b any) any
	mul(a, b any) any
	div(a, b any, at string) any
	neg(a any) any
	fromInt(n int64) any
}

type rexIntNum struct{}

func (rexIntNum) add(a, b any) any  { return a.(int64) + b.(int64) }
func (rexIntNum) sub(a, b any) any  { return a.(int64) - b.(int64) }
func (rexIntNum) mul(a, b any) any  { return a.(int64) * b.(int64) }
func (rexIntNum) div(a, b any, at string) any { return rexDiv(a.(int64), b.(int64), at) }
func (rexIntNum) neg(a any) any     { return -a.(int64) }
func (rexIntNum) fromInt(n int64) any { return n }

type rexFloatNum struct{}

func (rexFloatNum) add(a, b any) any  { return a.(float64) + b.(float64) }
func (rexFloatNum) sub(a, b any) any  { return a.(float64) - b.(float64) }
func (rexFloatNum) mul(a, b any) any  { return float64(a.(float64) * b.(float64)) } // see binop
func (rexFloatNum) div(a, b any, at string) any { return a.(float64) / b.(float64) }
func (rexFloatNum) neg(a any) any     { return -a.(float64) }
func (rexFloatNum) fromInt(n int64) any { return float64(n) }

// ---------------------------------------------------------------------------
// Core builtins
// ---------------------------------------------------------------------------

func rex_showInt(n int64) string {
	return rexstrconv.FormatInt(n, 10)
}

// rex_showFloat returns a Float as text: the shortest one that stands for the same number,
// with a decimal point or an exponent so that it looks like no Int. Very large and very
// small numbers have an exponent, from the same size on as in JavaScript.
func rex_showFloat(f float64) string {
	size := rexmath.Abs(f)
	switch {
	case rexmath.IsNaN(f):
		return "NaN"
	case rexmath.IsInf(f, 1):
		return "Infinity"
	case rexmath.IsInf(f, -1):
		return "-Infinity"
	case size >= 1e21 || size < 1e-6 && size > 0:
		s := rexstrconv.FormatFloat(f, 'e', -1, 64)
		return rexstrings.Replace(rexstrings.Replace(s, "e-0", "e-", 1), "e+0", "e+", 1)
	}
	s := rexstrconv.FormatFloat(f, 'f', -1, 64)
	if !rexstrings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

func rex_error(msg, at string) any { panic(&rexFailure{line: "error: " + msg, at: at}) }

func rex_todo(msg, at string) any { panic(&rexFailure{line: "TODO: " + msg, at: at}) }

// ---------------------------------------------------------------------------
// Failures
// ---------------------------------------------------------------------------

// See docs/actors-spec.md. A failure of a Rex program is a panic with a *rexFailure, which has the line to
// print. A panic with anything else comes from a companion file.
type rexFailure struct {
	line   string
	at     string // where in the source it happened, such as "line 3", or "" if that is not known or already in the line
	byZero string // "division" or "modulo", for Std:Result.try
}

// Error returns the text without what Rex puts in front, for a companion file that uses the failure as an error.
func (f *rexFailure) Error() string { return rexstrings.TrimPrefix(f.line, "error: ") }

func rexByZero(what, at string) {
	panic(&rexFailure{line: "error: " + what + " by zero", at: at, byZero: what})
}

// rex_fail returns what a function panics with that fails like error does.
func rex_fail(msg string) error { return &rexFailure{line: "error: " + msg} }

// rexAssert is an assert. at says where it is. values are the two that it compares, if they are known.
func rexAssert(is bool, at string, values ...string) {
	if !is {
		line := "assert failed at " + at
		if len(values) > 0 {
			line += "\n    left:  " + values[0] + "\n    right: " + values[1]
		}
		panic(&rexFailure{line: line})
	}
}

// rexQuoted returns a text for a message, so that one can see where it ends and what is in it.
func rexQuoted(text string) string {
	return "\"" + rexstrings.NewReplacer("\\", "\\\\", "\"", "\\\"", "\n", "\\n", "\r", "\\r", "\t", "\\t").Replace(text) + "\""
}

// rexFromGo returns what a companion file gave for an external as the type that the external has.
func rexFromGo[T any](value any, external string) T {
	if is, ok := value.(T); ok {
		return is
	}
	want := rexstrings.TrimPrefix(rexfmt.Sprintf("%T", (*T)(nil)), "*")
	panic(rexfmt.Sprintf("what Go has for the external %s is a value of the Go type %T, and not %s", external, value, want))
}

// rexWhatFailed returns what to print about a panic. It has to run before the functions that the panic has
// ended are gone, so in a deferred function.
func rexWhatFailed(reason any) string {
	if f, ok := reason.(*rexFailure); ok {
		if f.at != "" {
			return f.line + " (" + f.at + ")"
		}
		return f.line
	}
	return rexfmt.Sprintf("%v\n\n%s", reason, rexdebug.Stack())
}

// rexCatch runs something. If it fails, it returns what to print, and otherwise "".
func rexCatch(run func()) (failed string) {
	defer func() {
		if r := recover(); r != nil {
			failed = rexWhatFailed(r)
		}
	}()
	run()
	return ""
}

// rexMain runs a program: first its constants, then main, whose result is the exit code.
func rexMain(constants func(), main func() int64) {
	rexStart()
	code := int64(1)
	failed := rexCatch(func() {
		constants()
		code = main()
	})
	if failed != "" {
		rexfmt.Fprintln(rexos.Stderr, failed)
	}
	rexos.Exit(int(code))
}

// rexTest is a test block.
type rexTest struct {
	name string
	run  func()
	skip string // why it does not run, or ""
}

// rexTests runs the tests of which the name contains the first argument of the program, or all. What it prints is
// the same as in JavaScript (emitTestRunner in javascript_testmode.go).
func rexTests(constants func(), tests []rexTest) {
	rexStart()
	if failed := rexCatch(constants); failed != "" {
		rexfmt.Fprintf(rexos.Stderr, "FAIL: the tests did not start — %s\n", failed)
		rexos.Exit(1)
	}
	only := ""
	if len(rexos.Args) > 1 {
		only = rexos.Args[1]
	}
	passed, failed, skipped := 0, 0, 0
	for _, t := range tests {
		if !rexstrings.Contains(t.name, only) {
			skipped++
		} else if t.skip != "" {
			rexfmt.Fprintf(rexos.Stderr, "SKIP: %s — %s\n", t.name, t.skip)
			skipped++
		} else if problem := rexCatch(t.run); problem != "" {
			rexfmt.Fprintf(rexos.Stderr, "FAIL: %s — %s\n", t.name, problem)
			failed++
		} else {
			passed++
		}
	}
	rexfmt.Printf("%d passed, %d failed", passed, failed)
	if skipped > 0 {
		rexfmt.Printf(", %d skipped", skipped)
	}
	rexfmt.Println()
	if failed > 0 {
		rexos.Exit(1)
	}
}
`
