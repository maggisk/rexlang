package ir

import (
	"maps"
	"slices"

	"github.com/maggisk/rexlang/internal/resolve"
	"github.com/maggisk/rexlang/internal/symbol"
)

// This file turns tail calls into jumps. A tail call is a call whose result is the result
// of the function that it is in.
//
// If functions make tail calls of each other in a circle, also a single one of itself, they
// become a FuncGroup with Loop. So a program that only recurses in this way needs no stack
// for it. Other tail calls are calls like others: they do not lead back, so they do not pile
// up.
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
//
// If something else mentions go too, such as map (go 0) lists, it has to be a function. Then
// total only has a tail call of it. That is fine if go does not lead back to total. If it
// does, go exists twice: total has a copy that is joined to it, for the tail calls, and the
// function is for everything else. Verify knows this: no tail calls of functions lead back
// to where they started, with one exception. Functions in functions could double the code with
// each level, so a copy in a copy in a copy has no copies: it calls the functions in it.
//
// And this is only about calls of functions that are known. If a circle goes through the
// method of a dictionary, or through a function value, as in
//
//	count n acc = let next = count (n - 1) in next (acc + 1)
//
// it uses stack: what is called is not known here, or takes its arguments one by one.

// It takes two walks. The first one finds out which functions call each other at their end,
// and puts them into groups. The second one replaces the calls.

// looper does the first walk. It does not change the functions that it finds, but makes new
// ones, so that it can still copy the old ones.
type looper struct {
	mentions map[*symbol.Symbol]int // how often each local function is mentioned
	ends     map[*symbol.Symbol]*ending
	// Functions with the same number lead to each other with tail calls. It is not 0
	circles map[*symbol.Symbol]int
	copies  int // that this is in
}

// mostCopies is how deep a copy can be in others. So the code that a function has in n others
// can only grow with the third power of n, and not double n times.
const mostCopies = 3

// ending says how often each function is called at the end of another one. It is nil for
// code that is not at the end of any.
type ending struct {
	of    *symbol.Symbol // nil for a lambda
	calls map[*symbol.Symbol]int
}

// topLoops finds the loops in the functions at top level.
func topLoops(funcs []*Func) []*FuncGroup {
	l := newLooper(funcs)
	done := make([]*Func, len(funcs))
	for i, f := range funcs {
		done[i] = l.function(f)
	}
	groups := l.groups(done)
	for _, g := range groups {
		g.makeJumps()
	}
	return groups
}

// loopsIn finds the loops in a constant or a test, which are no functions.
func loopsIn(expr Expr) Expr {
	l := newLooper([]*Func{{Body: expr}})
	return makeJumps(l.expr(expr, nil), nil)
}

// newLooper finds the circles in some functions and all local ones in them.
func newLooper(funcs []*Func) *looper {
	l := &looper{mentions: map[*symbol.Symbol]int{}, ends: map[*symbol.Symbol]*ending{}, circles: map[*symbol.Symbol]int{}}
	number := map[*symbol.Symbol]int{}
	var all []*Func
	add := func(f *Func) {
		number[f.Sym] = len(all)
		all = append(all, f)
	}
	for _, f := range funcs {
		l.countMentions(f.Body)
		add(f)
		walk(f.Body, func(e Expr) {
			if e, ok := e.(EFuncs); ok {
				for _, g := range e.Groups {
					for _, f := range g.Funcs {
						add(f)
					}
				}
			}
		})
	}
	calls := make([][]int, len(all))
	for i, f := range all {
		tailCalls(f.Body, func(to *symbol.Symbol) {
			if j, ok := number[to]; ok {
				calls[i] = append(calls[i], j)
			}
		})
	}
	for i, circle := range resolve.Components(resolve.InOrder(len(all)), calls) {
		for _, j := range circle {
			l.circles[all[j].Sym] = i + 1
		}
	}
	return l
}

// tailCalls calls visit for each tail call of a function.
func tailCalls(body Expr, visit func(*symbol.Symbol)) {
	switch e := body.(type) {
	case EComplex:
		switch c := e.C.(type) {
		case CCall:
			visit(c.Sym)
		case CIf:
			tailCalls(c.Then, visit)
			tailCalls(c.Else, visit)
		case CMatch:
			for _, arm := range c.Arms {
				tailCalls(arm.Body, visit)
			}
		}
	case ELet:
		tailCalls(e.Body, visit)
	case EFuncs:
		tailCalls(e.Body, visit)
	case ELetDict:
		tailCalls(e.Body, visit)
	}
}

func (l *looper) countMentions(expr Expr) {
	Refs(expr, func(s *symbol.Symbol) {
		if s.Kind == symbol.Local {
			l.mentions[s]++
		}
	})
}

func (l *looper) function(f *Func) *Func {
	end := &ending{of: f.Sym, calls: map[*symbol.Symbol]int{}}
	l.ends[f.Sym] = end
	done := *f
	done.Body = l.expr(f.Body, end)
	return &done
}

// expr looks at an expression that stands at the end of a function, for which it counts
// the calls in end, or anywhere else if that is nil.
func (l *looper) expr(expr Expr, end *ending) Expr {
	switch e := expr.(type) {
	case EComplex:
		e.C = l.cexpr(e.C, end)
		return e
	case ELet:
		e.Bind, e.Body = l.cexpr(e.Bind, nil), l.expr(e.Body, end)
		return e
	case EFuncs:
		var before, funcs []*Func
		for _, g := range e.Groups {
			for _, f := range g.Funcs {
				before = append(before, f)
				funcs = append(funcs, l.function(f))
			}
		}
		e.Body = l.expr(e.Body, end)
		joined := l.joined(funcs, end)
		group := &FuncGroup{Joined: true}
		var rest []*Func
		for _, f := range funcs {
			if joined[f.Sym] {
				group.Funcs = append(group.Funcs, f)
			} else {
				rest = append(rest, f)
			}
		}
		if end != nil && l.copies < mostCopies {
			// Those that lead back to the function around them get a copy, if the code after them
			// or a function of the group calls them at its end. If only functions do that which
			// are none of the group, nothing would jump to the copy
			copied := map[*symbol.Symbol]bool{}
			copyCalled := func(calls map[*symbol.Symbol]int) {
				for i, f := range funcs {
					if calls[f.Sym] > 0 && !joined[f.Sym] && !copied[f.Sym] && l.circles[f.Sym.Original()] == l.circles[end.of.Original()] {
						copied[f.Sym] = true
						group.Funcs = append(group.Funcs, l.copy(before[i]))
					}
				}
			}
			copyCalled(end.calls)
			for i := 0; i < len(group.Funcs); i++ { // there can be more each time
				copyCalled(l.ends[group.Funcs[i].Sym].calls)
			}
		}
		e.Groups = l.groups(rest)
		if len(group.Funcs) > 0 {
			e.Groups = append(e.Groups, group)
			l.join(e, end)
		}
		return e
	case ELetDict:
		e.Body = l.expr(e.Body, end)
		return e
	}
	return expr
}

func (l *looper) cexpr(c CExpr, end *ending) CExpr {
	switch c := c.(type) {
	case CCall:
		if end != nil {
			end.calls[c.Sym]++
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
		c.Body = l.expr(c.Body, &ending{calls: map[*symbol.Symbol]int{}})
		return c
	case CBlock:
		c.Body = l.expr(c.Body, nil)
		return c
	}
	return c
}

// joined returns the local functions that are only called at the end of the code after
// them, for which end has the calls, or at the end of each other.
func (l *looper) joined(funcs []*Func, end *ending) map[*symbol.Symbol]bool {
	joined := map[*symbol.Symbol]bool{}
	if end == nil {
		return joined
	}
	for _, f := range funcs {
		joined[f.Sym] = true
	}
	for more := true; more; {
		more = false
		calls := map[*symbol.Symbol]int{}
		for to := range joined {
			calls[to] = end.calls[to]
			for from := range joined {
				calls[to] += l.ends[from].calls[to]
			}
		}
		for s, n := range calls {
			if n != l.mentions[s] {
				delete(joined, s)
				more = true
			}
		}
	}
	return joined
}

// copy returns a copy of a local function that will be joined to the one around it.
func (l *looper) copy(f *Func) *Func {
	l.copies++
	defer func() { l.copies-- }()
	copied := copyOf(f)
	l.countMentions(copied.Body)
	return l.function(copied)
}

// join completes the group of an EFuncs that is joined to another function, for which end has
// the calls.
func (l *looper) join(e EFuncs, end *ending) {
	group, to := e.Groups[len(e.Groups)-1], e.jumpTo()
	for _, f := range group.Funcs {
		for s, n := range l.ends[f.Sym].calls { // now these are at the end of the function around it
			end.calls[s] += n
			group.Loop = group.Loop || to[s] != nil
		}
	}
}

// jumpTo says for each function of which the tail calls become jumps what they jump to: the
// function itself if it is joined, or its copy.
func (e EFuncs) jumpTo() map[*symbol.Symbol]*symbol.Symbol {
	to, copies := map[*symbol.Symbol]*symbol.Symbol{}, map[*symbol.Symbol]*symbol.Symbol{}
	for _, f := range e.joined() {
		to[f.Sym], copies[f.Sym.CopyOf] = f.Sym, f.Sym
	}
	for _, g := range e.Groups {
		for _, f := range g.Funcs {
			if copied := copies[f.Sym]; copied != nil {
				to[f.Sym] = copied
			}
		}
	}
	return to
}

// groups puts functions together that jump to each other.
func (l *looper) groups(funcs []*Func) []*FuncGroup {
	number := map[*symbol.Symbol]int{}
	for i, f := range funcs {
		number[f.Sym] = i
	}
	calls := make([][]int, len(funcs))
	for i, f := range funcs {
		for s := range l.ends[f.Sym].calls {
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
	to := map[*symbol.Symbol]*symbol.Symbol{}
	if g.Loop {
		for _, f := range g.Funcs {
			to[f.Sym] = f.Sym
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
// jump can go to from here, see EFuncs.jumpTo. It is nil if this is not the end of a function.
func makeJumps(expr Expr, to map[*symbol.Symbol]*symbol.Symbol) Expr {
	inside := func(c CExpr, to map[*symbol.Symbol]*symbol.Symbol) CExpr {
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
			c.Body = makeJumps(c.Body, map[*symbol.Symbol]*symbol.Symbol{})
			return c
		case CBlock:
			c.Body = makeJumps(c.Body, nil)
			return c
		}
		return c
	}
	switch e := expr.(type) {
	case EComplex:
		if c, ok := e.C.(CCall); ok && to[c.Sym] != nil {
			c.Callee.Sym = to[c.Sym]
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
			maps.Copy(to, e.jumpTo())
			for _, f := range g.Funcs {
				f.Body = makeJumps(f.Body, to)
			}
			if g.Loop && len(g.Funcs) == 1 {
				g.Funcs[0].findFixed()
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
// itself, or also back to the one that it is joined to. Dictionaries that depend on nothing
// else are made before the first round.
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
