package codegen

// runtimeSource is the static Go runtime that gets extracted to every build directory.
// It provides types and helpers that companion files and generated code both depend on.
const runtimeSource = `package main

import (
	"fmt"
	"math"
	"os"
	"runtime"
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
func (rexIntNum) div(a, b any) any  { return a.(int64) / b.(int64) }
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

func rex_error(msg string) any {
	panic("error: " + msg)
}

func rex_todo(msg string) any {
	panic("TODO: " + msg)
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
