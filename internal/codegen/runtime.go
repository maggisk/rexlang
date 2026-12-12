package codegen

// runtimeSource is the static Go runtime that gets extracted to every build directory.
// It provides types and helpers that companion files and generated code both depend on.
const runtimeSource = `package main

import (
	"fmt"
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

// ---------------------------------------------------------------------------
// Tuples
// ---------------------------------------------------------------------------

type Tuple2 struct{ F0, F1 any }
type Tuple3 struct{ F0, F1, F2 any }
type Tuple4 struct{ F0, F1, F2, F3 any }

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

func rex_arith(a, b any, op string) any {
	// Runtime arithmetic dispatch for polymorphic Int/Float operations
	switch av := a.(type) {
	case int64:
		bv := b.(int64)
		switch op {
		case "+": return av + bv
		case "-": return av - bv
		case "*": return av * bv
		case "/": return av / bv
		}
	case float64:
		bv := b.(float64)
		switch op {
		case "+": return av + bv
		case "-": return av - bv
		case "*": return av * bv
		case "/": return av / bv
		}
	}
	panic(fmt.Sprintf("rex_arith: unsupported types %T %s %T", a, op, b))
}

// A function of a Rex program becomes rex_name, so helpers without that
// underscore cannot clash with one.
func rexNegate(a any) any {
	switch v := a.(type) {
	case int64:
		return -v
	case float64:
		return -v
	}
	panic(fmt.Sprintf("rexNegate: unsupported type %T", a))
}

// ---------------------------------------------------------------------------
// Records of a type that was not known when the code was generated
// ---------------------------------------------------------------------------

func rexGetField(rec any, field string) any {
	return reflect.ValueOf(rec).FieldByName(field).Interface()
}

// rexSetField returns a copy of a record in which the field at path has a new value.
func rexSetField(rec any, value any, path ...string) any {
	old := reflect.ValueOf(rec)
	changed := reflect.New(old.Type()).Elem()
	changed.Set(old)
	field := changed.FieldByName(path[0])
	if len(path) > 1 {
		value = rexSetField(field.Interface(), value, path[1:]...)
	}
	if value == nil {
		field.Set(reflect.Zero(field.Type()))
	} else {
		field.Set(reflect.ValueOf(value))
	}
	return changed.Interface()
}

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
		s := strconv.FormatFloat(val, 'g', -1, 64)
		if !strings.Contains(s, ".") && !strings.Contains(s, "e") && !strings.Contains(s, "E") {
			s += ".0"
		}
		return s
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
	case Tuple2:
		return "(" + rex_display(val.F0) + ", " + rex_display(val.F1) + ")"
	case Tuple3:
		return "(" + rex_display(val.F0) + ", " + rex_display(val.F1) + ", " + rex_display(val.F2) + ")"
	default:
		// Try to display ADTs using reflection: struct with $tag-like pattern
		rv := reflect.ValueOf(val)
		if rv.Kind() == reflect.Struct {
			t := rv.Type()
			name := t.Name()
			// Strip "Rex_TypeName_" prefix to get constructor name
			if idx := strings.LastIndex(name, "_"); idx >= 0 {
				ctorName := name[idx+1:]
				// Collect fields F0, F1, ...
				var fields []string
				for i := 0; i < rv.NumField(); i++ {
					if strings.HasPrefix(t.Field(i).Name, "F") {
						fields = append(fields, rex_display(rv.Field(i).Interface()))
					}
				}
				if len(fields) == 0 {
					return ctorName
				}
				return ctorName + " " + strings.Join(fields, " ")
			}
		}
		return fmt.Sprintf("%v", val)
	}
}

// ---------------------------------------------------------------------------
// Core builtins
// ---------------------------------------------------------------------------

func rex_showInt(v any) any {
	return strconv.FormatInt(v.(int64), 10)
}

func rex_showFloat(v any) any {
	s := strconv.FormatFloat(v.(float64), 'g', -1, 64)
	// Ensure floats always have a decimal point (e.g., "1" → "1.0")
	if !strings.Contains(s, ".") && !strings.Contains(s, "e") && !strings.Contains(s, "E") {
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
		f.(func(any) any)(nil)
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
