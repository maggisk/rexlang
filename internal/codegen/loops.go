package codegen

import (
	"fmt"
	"slices"

	"github.com/maggisk/rexlang/internal/ir"
	"github.com/maggisk/rexlang/internal/symbol"
)

// This file has what both backends need to know about loops.
//
// The functions of an ir.FuncGroup that jump to each other become one loop, of which each
// turn runs one of them. What a function gets is in variables of its own, or in those that
// it shares with the others. A jump sets these and goes on with the next turn. The body of
// the function only sees a copy, so a function that is made in it keeps the values of its
// turn.
//
// Functions that are joined to the one around them look the same, with the code before them
// in a block that a jump leaves:
//
//	enter: {
//	    ...
//	    xs_next = ...; break enter;
//	}
//	for (;;) {
//	    const xs = xs_next;
//	    ...
//	}

// loop is a loop that the code being emitted is in.
type loop struct {
	funcs []*ir.Func
	which string // the variable that says which function is next, or "" if there is only one
	// next has the variables with what each function gets: dictionaries, then arguments. It
	// is "" for what never changes and for what nothing mentions
	next    [][]string
	label   string
	labeled bool // something needs the label
	// enter is the block before the loop, while that is being emitted. Code that always ends
	// in a jump does not need a block: what comes after the jump is the loop
	enter   string
	isBlock bool
	entered bool // something leaves the block for the loop
}

// funcParam is a dictionary or argument that a function gets.
type funcParam struct {
	sym   *symbol.Symbol
	trait *symbol.Symbol // of a dictionary
	fixed bool
}

func paramsOf(f *ir.Func) []funcParam {
	var params []funcParam
	for _, d := range f.Dicts {
		params = append(params, funcParam{d.Sym, d.Trait, d.Fixed})
	}
	for _, p := range f.Params {
		params = append(params, funcParam{sym: p.Sym, fixed: p.Fixed})
	}
	return params
}

// jumpTo returns how to go to a function: which variables to set, and the statement that
// follows, or "". arg returns what the function gets, dictionaries first, and is only asked for what
// the function has a use for. loops are those around the jump, from the outside to the inside. If
// none of them has the function, ok is false.
func jumpTo(loops []*loop, to *symbol.Symbol, arg func(i int) string) (variables, values []string, then string, ok bool) {
	for i, l := range slices.Backward(loops) {
		n := slices.IndexFunc(l.funcs, func(f *ir.Func) bool { return f.Sym == to })
		if n < 0 {
			continue
		}
		for j, next := range l.next[n] {
			if next != "" {
				variables, values = append(variables, next), append(values, arg(j))
			}
		}
		if l.which != "" {
			variables, values = append(variables, l.which), append(values, fmt.Sprint(n))
		}
		// A loop further inside that has not started yet is no loop around this place
		isInside := slices.ContainsFunc(loops[i+1:], func(inner *loop) bool { return inner.enter == "" })
		switch {
		case l.enter != "" && l.isBlock:
			then, l.entered = "break "+l.enter, true
		case l.enter != "":
		case isInside:
			l.labeled = true
			then = "continue " + l.label
		default:
			then = "continue"
		}
		return variables, values, then, true
	}
	return nil, nil, "", false
}

// isOnePath reports whether an expression has no branches and ends in a jump to one of some
// functions.
func isOnePath(expr ir.Expr, funcs []*ir.Func) bool {
	switch e := expr.(type) {
	case ir.ELet:
		return isOnePath(e.Body, funcs)
	case ir.ELetDict:
		return isOnePath(e.Body, funcs)
	case ir.EFuncs:
		return !e.Groups[len(e.Groups)-1].Joined && isOnePath(e.Body, funcs)
	case ir.EJump:
		return slices.ContainsFunc(funcs, func(f *ir.Func) bool { return f.Sym == e.Sym })
	}
	return false
}
