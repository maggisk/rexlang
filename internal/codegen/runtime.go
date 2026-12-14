package codegen

// runtimeSource is the static Go runtime that gets extracted to every build directory.
// It provides types and helpers that companion files and generated code both depend on.
const runtimeSource = `package main

import (
	"fmt"
	"math"
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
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
	for i := len(os.Args) - 1; i > 0; i-- {
		args = &RexList{Head: os.Args[i], Tail: args}
	}
	return args
}

// ---------------------------------------------------------------------------
// Tuples
// ---------------------------------------------------------------------------

type Tuple2 struct{ F0, F1 any }
type Tuple3 struct{ F0, F1, F2 any }
type Tuple4 struct{ F0, F1, F2, F3 any }

// ---------------------------------------------------------------------------
// Numbers
// ---------------------------------------------------------------------------

// A function of a Rex program becomes rex_name, so names without that underscore
// cannot clash with one.

// rexNumber returns a number, which is no constant for Go then (see notConstant).
func rexNumber[T int64 | float64](n T) T { return n }

// rexDiv and rexMod divide Ints. They look for zero themselves, because Go's own panic does not say
// which of the two it was, or that it comes from a Rex program. Go leaves out its own check then.
func rexDiv(a, b int64) int64 {
	if b == 0 {
		panic(rexDivisionByZero)
	}
	return a / b
}

func rexMod(a, b int64) int64 {
	if b == 0 {
		panic(rexModuloByZero)
	}
	return a % b
}

// rexNum is arithmetic on a type that the code does not know. It is the dictionary of the
// trait Num.
type rexNum interface {
	add(a, b any) any
	sub(a, b any) any
	mul(a, b any) any
	div(a, b any) any
	neg(a any) any
	fromInt(n int64) any
}

type rexIntNum struct{}

func (rexIntNum) add(a, b any) any  { return a.(int64) + b.(int64) }
func (rexIntNum) sub(a, b any) any  { return a.(int64) - b.(int64) }
func (rexIntNum) mul(a, b any) any  { return a.(int64) * b.(int64) }
func (rexIntNum) div(a, b any) any  { return rexDiv(a.(int64), b.(int64)) }
func (rexIntNum) neg(a any) any     { return -a.(int64) }
func (rexIntNum) fromInt(n int64) any { return n }

type rexFloatNum struct{}

func (rexFloatNum) add(a, b any) any  { return a.(float64) + b.(float64) }
func (rexFloatNum) sub(a, b any) any  { return a.(float64) - b.(float64) }
func (rexFloatNum) mul(a, b any) any  { return float64(a.(float64) * b.(float64)) } // see binop
func (rexFloatNum) div(a, b any) any  { return a.(float64) / b.(float64) }
func (rexFloatNum) neg(a any) any     { return -a.(float64) }
func (rexFloatNum) fromInt(n int64) any { return float64(n) }

// ---------------------------------------------------------------------------
// Core builtins
// ---------------------------------------------------------------------------

func rex_showInt(n int64) string {
	return strconv.FormatInt(n, 10)
}

// rex_showFloat returns a Float as text: the shortest one that stands for the same number,
// with a decimal point or an exponent so that it looks like no Int. Very large and very
// small numbers have an exponent, from the same size on as in JavaScript.
func rex_showFloat(f float64) string {
	size := math.Abs(f)
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	case size >= 1e21 || size < 1e-6 && size > 0:
		s := strconv.FormatFloat(f, 'e', -1, 64)
		return strings.Replace(strings.Replace(s, "e-0", "e-", 1), "e+0", "e+", 1)
	}
	s := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

func rex_error(msg string) any { panic(rex_fail(msg)) }

func rex_todo(msg string) any { panic(&rexFailure{"TODO: " + msg}) }

// ---------------------------------------------------------------------------
// Failures
// ---------------------------------------------------------------------------

// See docs/actors-spec.md. A failure of a Rex program is a panic with a *rexFailure, which has the line to
// print. A panic with anything else comes from a companion file.
type rexFailure struct{ line string }

func (f *rexFailure) Error() string { return f.line }

var (
	rexDivisionByZero = rex_fail("division by zero")
	rexModuloByZero   = rex_fail("modulo by zero")
)

// rex_fail returns what a function panics with that fails like error does.
func rex_fail(msg string) *rexFailure { return &rexFailure{"error: " + msg} }

// rexAssert is an assert. at says where it is.
func rexAssert(is bool, at string) {
	if !is {
		panic(&rexFailure{"assert failed at " + at})
	}
}

// rexFromGo returns what the companion function of an external gave as the type that the external has.
func rexFromGo[T any](value any, external string) T {
	if is, ok := value.(T); ok {
		return is
	}
	want := strings.TrimPrefix(fmt.Sprintf("%T", (*T)(nil)), "*")
	panic(fmt.Sprintf("the Go function for the external %s returned a value of the Go type %T, and not %s", external, value, want))
}

// rexWhatFailed returns what to print about a panic. It has to run before the functions that the panic has
// ended are gone, so in a deferred function.
func rexWhatFailed(reason any) string {
	if f, ok := reason.(*rexFailure); ok {
		return f.line
	}
	return fmt.Sprintf("%v\n\n%s", reason, debug.Stack())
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
	code := int64(1)
	failed := rexCatch(func() {
		constants()
		code = main()
	})
	if failed != "" {
		fmt.Fprintln(os.Stderr, failed)
	}
	os.Exit(int(code))
}

// rexTest is a test block.
type rexTest struct {
	name string
	run  func()
}

// rexTests runs the tests of which the name contains the first argument of the program, or all. What it prints is
// the same as in JavaScript (emitTestRunner in javascript_testmode.go).
func rexTests(constants func(), tests []rexTest) {
	if failed := rexCatch(constants); failed != "" {
		fmt.Fprintf(os.Stderr, "FAIL: the tests did not start — %s\n", failed)
		os.Exit(1)
	}
	only := ""
	if len(os.Args) > 1 {
		only = os.Args[1]
	}
	passed, failed, skipped := 0, 0, 0
	for _, t := range tests {
		if !strings.Contains(t.name, only) {
			skipped++
		} else if problem := rexCatch(t.run); problem != "" {
			fmt.Fprintf(os.Stderr, "FAIL: %s — %s\n", t.name, problem)
			failed++
		} else {
			passed++
		}
	}
	fmt.Printf("%d passed, %d failed", passed, failed)
	if skipped > 0 {
		fmt.Printf(", %d skipped", skipped)
	}
	fmt.Println()
	if failed > 0 {
		os.Exit(1)
	}
}

// ---------------------------------------------------------------------------
// Function application
// ---------------------------------------------------------------------------

func rex__apply(f any, arg any) any {
	switch fn := f.(type) {
	case func(any) any:
		return fn(arg)
	default:
		panic("rex__apply: not a function")
	}
}

// ---------------------------------------------------------------------------
// Actor runtime
// ---------------------------------------------------------------------------

type RexPid struct {
	ch   chan any
	id   int64
	done chan struct{} // closed when the goroutine exits (for monitoring)
}

var rexPidCounter int64
var rexPidMu sync.Mutex

var rexGoroutineSelf sync.Map

func rexNextPidID() int64 {
	rexPidMu.Lock()
	rexPidCounter++
	id := rexPidCounter
	rexPidMu.Unlock()
	return id
}

var rexMainPid = &RexPid{ch: make(chan any, 1024), id: 0, done: make(chan struct{})}

func rexGoroutineID() int64 {
	var buf [64]byte
	n := runtime.Stack(buf[:], false)
	s := string(buf[:n])
	s = s[len("goroutine "):]
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			s = s[:i]
			break
		}
	}
	id, _ := strconv.ParseInt(s, 10, 64)
	return id
}

func init() {
	rexGoroutineSelf.Store(rexGoroutineID(), rexMainPid)
}

func rexGetSelf() *RexPid {
	v, ok := rexGoroutineSelf.Load(rexGoroutineID())
	if !ok { return rexMainPid }
	return v.(*RexPid)
}

func rex_spawn(f any) any {
	pid := &RexPid{ch: make(chan any, 1024), id: rexNextPidID(), done: make(chan struct{})}
	go func() {
		gid := rexGoroutineID()
		rexGoroutineSelf.Store(gid, pid)
		defer close(pid.done)
		defer rexGoroutineSelf.Delete(gid)
		defer func() {
			if r := recover(); r != nil {
				fmt.Fprintln(os.Stderr, r)
			}
		}()
		f.(func(any) any)(pid)
	}()
	return pid
}

func rex_send(pid any, msg any) any {
	pid.(*RexPid).ch <- msg
	return nil
}

func rex_call(targetPid any, msgFn any) any {
	replyPid := &RexPid{ch: make(chan any, 1), id: rexNextPidID(), done: make(chan struct{})}
	fn := msgFn.(func(any) any)
	msg := fn(replyPid)
	targetPid.(*RexPid).ch <- msg
	return <-replyPid.ch
}
`
