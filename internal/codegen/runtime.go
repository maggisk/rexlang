package codegen

// runtimeSource is the static Go runtime that gets extracted to every build directory.
// It provides types and helpers that companion files and generated code both depend on.
const runtimeSource = `package main

import (
	"fmt"
	"math"
	"os"
	"reflect"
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

// rexList returns a value as a list. Nothing at all counts as an empty one.
func rexList(v any) *RexList {
	list, _ := v.(*RexList)
	return list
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

func (t Tuple2) rexItems() []any { return []any{t.F0, t.F1} }
func (t Tuple3) rexItems() []any { return []any{t.F0, t.F1, t.F2} }
func (t Tuple4) rexItems() []any { return []any{t.F0, t.F1, t.F2, t.F3} }

// ---------------------------------------------------------------------------
// Equality
// ---------------------------------------------------------------------------

func rex_eq(a, b any) bool {
	switch av := a.(type) {
	case int64:
		bv, ok := b.(int64); return ok && av == bv
	case float64:
		bv, ok := b.(float64); return ok && av == bv
	case string:
		bv, ok := b.(string); return ok && av == bv
	case bool:
		bv, ok := b.(bool); return ok && av == bv
	case nil:
		return b == nil
	case *RexList:
		bv, ok := b.(*RexList)
		if !ok { return false }
		if av == nil && bv == nil { return true }
		if av == nil || bv == nil { return false }
		return rex_eq(av.Head, bv.Head) && rex_eq(av.Tail, bv.Tail)
	default:
		return reflect.DeepEqual(a, b)
	}
}

// ---------------------------------------------------------------------------
// Comparison
// ---------------------------------------------------------------------------

func rex_compare(a, b any) int {
	switch av := a.(type) {
	case int64:
		bv := b.(int64)
		if av < bv { return -1 }
		if av > bv { return 1 }
		return 0
	case float64:
		bv := b.(float64)
		if av < bv { return -1 }
		if av > bv { return 1 }
		return 0
	case string:
		bv := b.(string)
		if av < bv { return -1 }
		if av > bv { return 1 }
		return 0
	case bool:
		bv := b.(bool)
		ai, bi := 0, 0
		if av { ai = 1 }
		if bv { bi = 1 }
		if ai < bi { return -1 }
		if ai > bi { return 1 }
		return 0
	}
	return 0
}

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
	fromInt(n any) any
}

type rexIntNum struct{}

func (rexIntNum) add(a, b any) any  { return a.(int64) + b.(int64) }
func (rexIntNum) sub(a, b any) any  { return a.(int64) - b.(int64) }
func (rexIntNum) mul(a, b any) any  { return a.(int64) * b.(int64) }
func (rexIntNum) div(a, b any) any  { return a.(int64) / b.(int64) }
func (rexIntNum) neg(a any) any     { return -a.(int64) }
func (rexIntNum) fromInt(n any) any { return n }

type rexFloatNum struct{}

func (rexFloatNum) add(a, b any) any  { return a.(float64) + b.(float64) }
func (rexFloatNum) sub(a, b any) any  { return a.(float64) - b.(float64) }
func (rexFloatNum) mul(a, b any) any  { return a.(float64) * b.(float64) }
func (rexFloatNum) div(a, b any) any  { return a.(float64) / b.(float64) }
func (rexFloatNum) neg(a any) any     { return -a.(float64) }
func (rexFloatNum) fromInt(n any) any { return float64(n.(int64)) }

// ---------------------------------------------------------------------------
// Display
// ---------------------------------------------------------------------------

func rex_display(v any) string {
	switch val := v.(type) {
	case nil:
		return "()"
	case int64:
		return strconv.FormatInt(val, 10)
	case float64:
		return rexFloatText(val)
	case string:
		return val
	case bool:
		if val { return "true" }
		return "false"
	case *RexList:
		if val == nil { return "[]" }
		var parts []string
		for l := val; l != nil; l = l.Tail {
			parts = append(parts, rex_display(l.Head))
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case interface{ rexItems() []any }: // a tuple
		var parts []string
		for _, item := range val.rexItems() {
			parts = append(parts, rex_display(item))
		}
		return "(" + strings.Join(parts, ", ") + ")"
	default:
		// The value of a constructor, with its arguments in F0, F1, ...
		named, ok := val.(interface{ rexName() string })
		if !ok {
			return fmt.Sprintf("%v", val)
		}
		text := named.rexName()
		rv := reflect.ValueOf(val)
		for i := 0; i < rv.NumField(); i++ {
			if strings.HasPrefix(rv.Type().Field(i).Name, "F") {
				text += " " + rex_display(rv.Field(i).Interface())
			}
		}
		return text
	}
}

// ---------------------------------------------------------------------------
// Core builtins
// ---------------------------------------------------------------------------

func rex_showInt(v any) any {
	return strconv.FormatInt(v.(int64), 10)
}

func rex_showFloat(v any) any {
	return rexFloatText(v.(float64))
}

// rexFloatText returns a Float as text: the shortest one that stands for the same number,
// with a decimal point or an exponent so that it looks like no Int. Very large and very
// small numbers have an exponent, from the same size on as in JavaScript.
func rexFloatText(f float64) string {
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

func rex_not(v any) any {
	return !v.(bool)
}

func rex_error(msg any) any {
	panic(fmt.Sprintf("error: %s", msg.(string)))
}

func rex_todo(msg any) any {
	panic(fmt.Sprintf("TODO: %s", msg.(string)))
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
