package ir

import (
	"slices"

	"github.com/maggisk/rexlang/internal/resolve"
	"github.com/maggisk/rexlang/internal/symbol"
)

// This file turns tail calls into jumps. A tail call is a call whose result is the result
// of the function that it is in. If functions make tail calls of each other in a circle,
// also a single one of itself, they become a FuncGroup with Loop. So a program that only
// recurses in this way needs no stack for it. Other tail calls are calls like others: each
// leads to a function that cannot come back this way, so they do not pile up.

// makeLoops finds the loops among functions that can use each other, and in all of them.
func makeLoops(groups []*FuncGroup) []*FuncGroup {
	var funcs []*Func
	number := map[*symbol.Symbol]int{}
	for _, g := range groups {
		for _, f := range g.Funcs {
			f.Body = localLoops(f.Body)
			number[f.Sym] = len(funcs)
			funcs = append(funcs, f)
		}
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
			g.makeLoop()
		}
		out[i] = g
	}
	return out
}

// makeLoop replaces the tail calls in a loop by jumps.
func (g *FuncGroup) makeLoop() {
	var jumps []EJump
	for _, f := range g.Funcs {
		f.Body = tailCalls(f.Body, func(c CCall) Expr {
			if !slices.ContainsFunc(g.Funcs, func(f *Func) bool { return f.Sym == c.Sym }) {
				return nil
			}
			jump := EJump{Callee: c.Callee, Args: c.Args, Ty: c.Ty}
			jumps = append(jumps, jump)
			return jump
		})
	}
	if len(g.Funcs) > 1 {
		return
	}
	f := g.Funcs[0]
	fixed := map[*symbol.Symbol]bool{}
	for i := range f.Dicts {
		d := &f.Dicts[i]
		d.Fixed = !slices.ContainsFunc(jumps, func(j EJump) bool { return j.Dicts[i] != d.Sym })
		if !d.Fixed {
			fixed[d.Sym] = false
		}
	}
	for i := range f.Params {
		p := &f.Params[i]
		p.Fixed = !slices.ContainsFunc(jumps, func(j EJump) bool {
			v, ok := j.Args[i].(AVar)
			return !ok || v.Sym != p.Sym
		})
	}
	// Dictionaries that are the same in every round are made before the first
	f.Body = liftDicts(f.Body, func(d DictDef) bool {
		for _, need := range d.Needs {
			if _, changes := fixed[need]; changes {
				fixed[d.Sym] = false
				return false
			}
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
		e.Body = tailCalls(e.Body, visit)
		return e
	case ELetDict:
		e.Body = tailCalls(e.Body, visit)
		return e
	}
	return expr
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

// localLoops finds the loops among the local functions in an expression.
func localLoops(expr Expr) Expr {
	inside := func(c CExpr) CExpr {
		switch c := c.(type) {
		case CIf:
			c.Then, c.Else = localLoops(c.Then), localLoops(c.Else)
			return c
		case CMatch:
			c.Arms = slices.Clone(c.Arms)
			for i, arm := range c.Arms {
				c.Arms[i].Body = localLoops(arm.Body)
			}
			return c
		case CLambda:
			c.Body = localLoops(c.Body)
			return c
		case CBlock:
			c.Body = localLoops(c.Body)
			return c
		}
		return c
	}
	switch e := expr.(type) {
	case EComplex:
		e.C = inside(e.C)
		return e
	case ELet:
		e.Bind, e.Body = inside(e.Bind), localLoops(e.Body)
		return e
	case EFuncs:
		e.Groups, e.Body = makeLoops(e.Groups), localLoops(e.Body)
		return e
	case ELetDict:
		e.Body = localLoops(e.Body)
		return e
	}
	return expr
}
