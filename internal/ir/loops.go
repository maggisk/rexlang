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

// It takes two walks. The first one finds out which functions call each other at their end,
// and puts them into groups. The second one replaces the calls.

// looper does the first walk.
type looper struct {
	mentions map[*symbol.Symbol]int // how often each local function is mentioned
	ends     map[*Func]tailCalls
}

// tailCalls says how often each function is called at the end of another one. It is nil for
// code that is not at the end of any.
type tailCalls map[*symbol.Symbol]int

// topLoops finds the loops in the functions at top level.
func topLoops(funcs []*Func) []*FuncGroup {
	l := &looper{ends: map[*Func]tailCalls{}}
	for _, f := range funcs {
		l.countMentions(f.Body)
		l.function(f)
	}
	groups := l.groups(funcs)
	for _, g := range groups {
		g.makeJumps()
	}
	return groups
}

// loopsIn finds the loops in a constant or a test, which are no functions.
func loopsIn(expr Expr) Expr {
	l := &looper{ends: map[*Func]tailCalls{}}
	l.countMentions(expr)
	return makeJumps(l.expr(expr, nil), nil)
}

func (l *looper) countMentions(expr Expr) {
	l.mentions = map[*symbol.Symbol]int{}
	Refs(expr, func(s *symbol.Symbol) {
		if s.Kind == symbol.Local {
			l.mentions[s]++
		}
	})
}

func (l *looper) function(f *Func) {
	l.ends[f] = tailCalls{}
	f.Body = l.expr(f.Body, l.ends[f])
}

// expr looks at an expression that stands at the end of a function, for which it counts
// the calls in end, or anywhere else if that is nil.
func (l *looper) expr(expr Expr, end tailCalls) Expr {
	switch e := expr.(type) {
	case EComplex:
		e.C = l.cexpr(e.C, end)
		return e
	case ELet:
		e.Bind, e.Body = l.cexpr(e.Bind, nil), l.expr(e.Body, end)
		return e
	case EFuncs:
		var funcs []*Func
		for _, g := range e.Groups {
			for _, f := range g.Funcs {
				l.function(f)
				funcs = append(funcs, f)
			}
		}
		e.Body = l.expr(e.Body, end)
		joined := l.joined(funcs, end)
		e.Groups = l.groups(slices.DeleteFunc(funcs, func(f *Func) bool { return joined != nil && slices.Contains(joined.Funcs, f) }))
		if joined != nil {
			e.Groups = append(e.Groups, joined)
		}
		return e
	case ELetDict:
		e.Body = l.expr(e.Body, end)
		return e
	}
	return expr
}

func (l *looper) cexpr(c CExpr, end tailCalls) CExpr {
	switch c := c.(type) {
	case CCall:
		if end != nil {
			end[c.Sym]++
		}
	case CIf:
		c.Then, c.Else = l.expr(c.Then, end), l.expr(c.Else, end)
		return c
	case CMatch:
		c.Arms = slices.Clone(c.Arms)
		for i, arm := range c.Arms {
			c.Arms[i].Body = l.expr(arm.Body, end)
		}
		return c
	case CLambda:
		c.Body = l.expr(c.Body, tailCalls{})
		return c
	case CBlock:
		c.Body = l.expr(c.Body, nil)
		return c
	}
	return c
}

// joined returns the local functions that are only called at the end of the code after
// them, for which end has the calls, or at the end of each other. It is nil if there are
// none.
func (l *looper) joined(funcs []*Func, end tailCalls) *FuncGroup {
	if end == nil {
		return nil
	}
	joined := slices.Clone(funcs)
	for more := true; more; {
		calls := map[*symbol.Symbol]int{}
		for _, to := range joined {
			calls[to.Sym] = end[to.Sym]
			for _, from := range joined {
				calls[to.Sym] += l.ends[from][to.Sym]
			}
		}
		before := len(joined)
		joined = slices.DeleteFunc(joined, func(f *Func) bool { return calls[f.Sym] != l.mentions[f.Sym] })
		more = len(joined) < before
	}
	if len(joined) == 0 {
		return nil
	}
	g := &FuncGroup{Funcs: joined, Joined: true}
	for _, from := range joined {
		for _, to := range joined {
			g.Loop = g.Loop || l.ends[from][to.Sym] > 0
		}
		for s, n := range l.ends[from] { // now these are at the end of the function around them
			end[s] += n
		}
	}
	return g
}

// groups puts functions together that jump to each other.
func (l *looper) groups(funcs []*Func) []*FuncGroup {
	number := map[*symbol.Symbol]int{}
	for i, f := range funcs {
		number[f.Sym] = i
	}
	calls := make([][]int, len(funcs))
	for i, f := range funcs {
		for s := range l.ends[f] {
			if j, ok := number[s]; ok {
				calls[i] = append(calls[i], j)
			}
		}
		slices.Sort(calls[i]) // a map has no order
	}
	// A loop stands where the first of its functions did
	components := resolve.Components(resolve.InOrder(len(funcs)), calls)
	slices.SortFunc(components, func(a, b []int) int { return a[0] - b[0] })
	groups := make([]*FuncGroup, len(components))
	for i, component := range components {
		groups[i] = &FuncGroup{Loop: len(component) > 1 || slices.Contains(calls[component[0]], component[0])}
		for _, j := range component {
			groups[i].Funcs = append(groups[i].Funcs, funcs[j])
		}
	}
	return groups
}

// makeJumps replaces the calls in a group that is not joined to another function.
func (g *FuncGroup) makeJumps() {
	to := map[*symbol.Symbol]bool{}
	if g.Loop {
		for _, f := range g.Funcs {
			to[f.Sym] = true
		}
	}
	for _, f := range g.Funcs {
		f.Body = makeJumps(f.Body, to)
	}
	if g.Loop && len(g.Funcs) == 1 {
		g.Funcs[0].findFixed()
	}
}

// makeJumps makes jumps of the calls of some functions in an expression. to has those that a
// jump can go to from here. It is nil if this is not the end of a function.
func makeJumps(expr Expr, to map[*symbol.Symbol]bool) Expr {
	inside := func(c CExpr, to map[*symbol.Symbol]bool) CExpr {
		switch c := c.(type) {
		case CIf:
			c.Then, c.Else = makeJumps(c.Then, to), makeJumps(c.Else, to)
			return c
		case CMatch:
			c.Arms = slices.Clone(c.Arms)
			for i, arm := range c.Arms {
				c.Arms[i].Body = makeJumps(arm.Body, to)
			}
			return c
		case CLambda:
			c.Body = makeJumps(c.Body, map[*symbol.Symbol]bool{})
			return c
		case CBlock:
			c.Body = makeJumps(c.Body, nil)
			return c
		}
		return c
	}
	switch e := expr.(type) {
	case EComplex:
		if c, ok := e.C.(CCall); ok && to[c.Sym] {
			return EJump{Callee: c.Callee, Args: c.Args, Ty: c.Ty}
		}
		e.C = inside(e.C, to)
		return e
	case ELet:
		e.Bind, e.Body = inside(e.Bind, nil), makeJumps(e.Body, to)
		return e
	case EFuncs:
		for _, g := range e.Groups {
			if !g.Joined {
				g.makeJumps()
				continue
			}
			for _, f := range g.Funcs {
				to[f.Sym] = true
			}
			for _, f := range g.Funcs {
				f.Body = makeJumps(f.Body, to)
			}
		}
		e.Body = makeJumps(e.Body, to)
		return e
	case ELetDict:
		e.Body = makeJumps(e.Body, to)
		return e
	}
	return expr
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
