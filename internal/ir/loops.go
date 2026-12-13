package ir

import (
	"slices"

	"github.com/maggisk/rexlang/internal/resolve"
	"github.com/maggisk/rexlang/internal/symbol"
)

// This file turns tail calls into jumps. A tail call is a call whose result is the result
// of the function that it is in.
//
// If functions make tail calls of each other in a circle, also a single one of itself, they
// become a FuncGroup with Loop. So a program that only recurses in this way needs no stack
// for it. Other tail calls are calls like others: each leads to a function that cannot come
// back this way, so they do not pile up.
//
// A local function that is only ever called at the end of the function around it is no
// function at all then. It is Joined to it, and calling it is a jump. In
//
//	total xs =
//	    let rec go acc rest =
//	        match rest
//	            when [x|more] ->
//	                go (acc + x) more
//	            when [] ->
//	                acc
//	    in go 0 xs
//
// go becomes a loop in total. If go made tail calls of total, both would be part of one loop.

// loopsIn finds the loops in an expression. atEnd says that it is the end of a function, so
// that what it results in is the result of that.
func loopsIn(expr Expr, atEnd bool) Expr {
	inside := func(c CExpr, atEnd bool) CExpr {
		switch c := c.(type) {
		case CIf:
			c.Then, c.Else = loopsIn(c.Then, atEnd), loopsIn(c.Else, atEnd)
			return c
		case CMatch:
			c.Arms = slices.Clone(c.Arms)
			for i, arm := range c.Arms {
				c.Arms[i].Body = loopsIn(arm.Body, atEnd)
			}
			return c
		case CLambda:
			c.Body = loopsIn(c.Body, true)
			return c
		case CBlock:
			c.Body = loopsIn(c.Body, false)
			return c
		}
		return c
	}
	switch e := expr.(type) {
	case EComplex:
		e.C = inside(e.C, atEnd)
		return e
	case ELet:
		e.Bind, e.Body = inside(e.Bind, false), loopsIn(e.Body, atEnd)
		return e
	case EFuncs:
		var funcs []*Func
		for _, g := range e.Groups {
			for _, f := range g.Funcs {
				f.Body = loopsIn(f.Body, true)
				funcs = append(funcs, f)
			}
		}
		e.Body = loopsIn(e.Body, atEnd)
		var joined []*Func
		if atEnd {
			joined = e.join(funcs)
		}
		e.Groups = makeLoops(slices.DeleteFunc(funcs, func(f *Func) bool { return slices.Contains(joined, f) }))
		if len(joined) > 0 {
			g := &FuncGroup{Funcs: joined, Joined: true}
			for _, f := range joined {
				jumps(f.Body, func(j EJump) {
					g.Loop = g.Loop || slices.ContainsFunc(joined, func(f *Func) bool { return f.Sym == j.Sym })
				})
			}
			e.Groups = append(e.Groups, g)
		}
		return e
	case ELetDict:
		e.Body = loopsIn(e.Body, atEnd)
		return e
	}
	return expr
}

// join finds the local functions that are only called at the end of e, or at the end of each
// other, and replaces these calls by jumps.
func (e *EFuncs) join(funcs []*Func) []*Func {
	mentions := map[*symbol.Symbol]int{}
	Refs(*e, func(s *symbol.Symbol) { mentions[s]++ })
	joined := slices.Clone(funcs)
	for {
		calls := map[*symbol.Symbol]int{}
		note := func(c CCall) Expr { calls[c.Sym]++; return nil }
		tailCalls(e.Body, note)
		for _, f := range joined {
			tailCalls(f.Body, note)
		}
		before := len(joined)
		joined = slices.DeleteFunc(joined, func(f *Func) bool { return calls[f.Sym] != mentions[f.Sym] })
		if len(joined) == before {
			break
		}
	}
	jump := jumpTo(joined)
	e.Body = tailCalls(e.Body, jump)
	for _, f := range joined {
		f.Body = tailCalls(f.Body, jump)
	}
	return joined
}

// jumpTo returns a function that makes jumps of the calls of some functions.
func jumpTo(funcs []*Func) func(CCall) Expr {
	return func(c CCall) Expr {
		if !slices.ContainsFunc(funcs, func(f *Func) bool { return f.Sym == c.Sym }) {
			return nil
		}
		return EJump{Callee: c.Callee, Args: c.Args, Ty: c.Ty}
	}
}

// makeLoops groups functions that can use each other. The loops in them have been found.
func makeLoops(funcs []*Func) []*FuncGroup {
	number := map[*symbol.Symbol]int{}
	for i, f := range funcs {
		number[f.Sym] = i
	}
	calls := make([][]int, len(funcs))
	for i, f := range funcs {
		tailCalls(f.Body, func(c CCall) Expr {
			if j, ok := number[c.Sym]; ok {
				calls[i] = append(calls[i], j)
			}
			return nil
		})
	}
	// A loop stands where the first of its functions did
	components := resolve.Components(resolve.InOrder(len(funcs)), calls)
	slices.SortFunc(components, func(a, b []int) int { return a[0] - b[0] })
	out := make([]*FuncGroup, len(components))
	for i, component := range components {
		g := &FuncGroup{Loop: len(component) > 1 || slices.Contains(calls[component[0]], component[0])}
		for _, j := range component {
			g.Funcs = append(g.Funcs, funcs[j])
		}
		if g.Loop {
			jump := jumpTo(g.Funcs)
			for _, f := range g.Funcs {
				f.Body = tailCalls(f.Body, jump)
			}
		}
		if g.Loop && len(g.Funcs) == 1 {
			g.Funcs[0].findFixed()
		}
		out[i] = g
	}
	return out
}

// findFixed finds out what is the same in all rounds of a function that only jumps to
// itself. Dictionaries that depend on nothing else are made before the first round.
func (f *Func) findFixed() {
	for i := range f.Dicts {
		f.Dicts[i].Fixed = true
	}
	for i := range f.Params {
		f.Params[i].Fixed = true
	}
	jumps(f.Body, func(j EJump) {
		if j.Sym != f.Sym {
			return
		}
		for i, d := range j.Dicts {
			f.Dicts[i].Fixed = f.Dicts[i].Fixed && d == f.Dicts[i].Sym
		}
		for i, arg := range j.Args {
			v, ok := arg.(AVar)
			f.Params[i].Fixed = f.Params[i].Fixed && ok && v.Sym == f.Params[i].Sym
		}
	})
	changes := map[*symbol.Symbol]bool{}
	for _, d := range f.Dicts {
		changes[d.Sym] = !d.Fixed
	}
	f.Body = liftDicts(f.Body, func(d DictDef) bool {
		if slices.ContainsFunc(d.Needs, func(need *symbol.Symbol) bool { return changes[need] }) {
			changes[d.Sym] = true
			return false
		}
		f.Entry = append(f.Entry, d)
		return true
	})
}

// tailCalls calls visit for the tail calls of a function, and replaces those for which the
// result is not nil.
func tailCalls(expr Expr, visit func(CCall) Expr) Expr {
	switch e := expr.(type) {
	case EComplex:
		switch c := e.C.(type) {
		case CCall:
			if to := visit(c); to != nil {
				return to
			}
		case CIf:
			c.Then, c.Else = tailCalls(c.Then, visit), tailCalls(c.Else, visit)
			return EComplex{C: c}
		case CMatch:
			c.Arms = slices.Clone(c.Arms)
			for i, arm := range c.Arms {
				c.Arms[i].Body = tailCalls(arm.Body, visit)
			}
			return EComplex{C: c}
		}
	case ELet:
		e.Body = tailCalls(e.Body, visit)
		return e
	case EFuncs:
		for _, f := range e.joined() {
			f.Body = tailCalls(f.Body, visit)
		}
		e.Body = tailCalls(e.Body, visit)
		return e
	case ELetDict:
		e.Body = tailCalls(e.Body, visit)
		return e
	}
	return expr
}

// joined returns the functions that are parts of the one around them.
func (e EFuncs) joined() []*Func {
	if last := e.Groups[len(e.Groups)-1]; last.Joined {
		return last.Funcs
	}
	return nil
}

// jumps calls visit for the jumps of a function.
func jumps(expr Expr, visit func(EJump)) {
	switch e := expr.(type) {
	case EComplex:
		switch c := e.C.(type) {
		case CIf:
			jumps(c.Then, visit)
			jumps(c.Else, visit)
		case CMatch:
			for _, arm := range c.Arms {
				jumps(arm.Body, visit)
			}
		}
	case ELet:
		jumps(e.Body, visit)
	case EFuncs:
		for _, f := range e.joined() {
			jumps(f.Body, visit)
		}
		jumps(e.Body, visit)
	case ELetDict:
		jumps(e.Body, visit)
	case EJump:
		visit(e)
	}
}

// liftDicts removes the dictionaries for which take returns true that a function makes in
// its body. It does not look into functions in it: what those make depends on what they get.
func liftDicts(expr Expr, take func(DictDef) bool) Expr {
	inside := func(c CExpr) CExpr {
		switch c := c.(type) {
		case CIf:
			c.Then, c.Else = liftDicts(c.Then, take), liftDicts(c.Else, take)
			return c
		case CMatch:
			c.Arms = slices.Clone(c.Arms)
			for i, arm := range c.Arms {
				c.Arms[i].Body = liftDicts(arm.Body, take)
			}
			return c
		case CBlock:
			c.Body = liftDicts(c.Body, take)
			return c
		}
		return c
	}
	switch e := expr.(type) {
	case EComplex:
		e.C = inside(e.C)
		return e
	case ELet:
		e.Bind, e.Body = inside(e.Bind), liftDicts(e.Body, take)
		return e
	case EFuncs:
		e.Body = liftDicts(e.Body, take)
		return e
	case ELetDict:
		taken := take(e.DictDef)
		e.Body = liftDicts(e.Body, take)
		if taken {
			return e.Body
		}
		return e
	}
	return expr
}
