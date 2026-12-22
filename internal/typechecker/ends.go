package typechecker

import (
	"slices"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// This file finds methods that can never be worked out, because that needs the same method
// again, as in
//
//	impl Decode Tree where
//	    decoder = map2 Tree (field "name" string) (field "kids" (list decoder))
//
// It says so only if that is certain. What is in a function does not count, because it runs
// later, if at all, and neither does what only one branch of an if or match needs. What a
// function does with its arguments is not looked at either. A method that lacks arguments does
// nothing where it is mentioned, so this is right:
//
//	impl Show Tree where
//	    show = showWith show

// maxSteps is how many uses of methods are followed from one. With evidence that grows from
// one use to the next there would be no end.
const maxSteps = 10000

// methodsEnd requires that no method needs itself to be worked out.
func (tc *checker) methodsEnd(methods []checkedMethod) error {
	for _, m := range methods {
		if tc.needsItselfFirst(m.tree) {
			return errorAt(m.line, "in %s, '%s' takes no argument, so it is worked out where it is used, and that needs it again, so it would never end. %s",
				m.impl, m.method.sym.Name, tc.laterInstead(m.trait.Sym))
		}
	}
	return nil
}

// laterInstead tells how a method of a trait can use itself.
func (tc *checker) laterInstead(trait *symbol.Symbol) string {
	if trait == tc.source.Json.Decode {
		return "For what is inside of the value, write succeed () |> andThen (\\_ -> decoder), which looks for the decoder when there is something to decode"
	}
	return "Use it inside of a function that runs later"
}

// needsItselfFirst reports whether a method or constant is certain to be worked out again
// before it is complete.
func (tc *checker) needsItselfFirst(b *core.Binding) bool {
	w := &working{tc: tc, target: b, seen: map[use]bool{}, takes: map[*core.Binding]int{}, known: map[mentionOf]*surroundings{}}
	return w.isWorkedOut(b) && w.leadsTo(b.Body, nil)
}

// working follows what is worked out for one method or constant, the target.
type working struct {
	tc     *checker
	target *core.Binding
	seen   map[use]bool          // whether it leads to the target
	takes  map[*core.Binding]int // see missing
	known  map[mentionOf]*surroundings
}

// surroundings are what is known where a body is worked out: evidence for the constraints
// that it can use. That evidence can use the constraints of the place where it stands, which
// has surroundings of its own. For the constraints of the target nothing is known.
type surroundings struct {
	constraints []types.Constraint
	evidence    []core.Evidence
	outer       *surroundings
}

// use is a method or definition with what it gets.
type use struct {
	body *core.Binding
	in   *surroundings
}

// mentionOf is a *core.ByImpl or *core.Var in some surroundings. There is one *surroundings
// for each.
type mentionOf struct {
	what  any
	outer *surroundings
}

func (w *working) surroundings(what any, constraints []types.Constraint, evidence []core.Evidence, outer *surroundings) *surroundings {
	if len(constraints) == 0 {
		return nil
	}
	key := mentionOf{what, outer}
	if w.known[key] == nil {
		w.known[key] = &surroundings{constraints, evidence, outer}
	}
	return w.known[key]
}

// leadsTo reports whether evaluating an expression is certain to work out the target.
func (w *working) leadsTo(expr core.Expr, in *surroundings) bool {
	found := false
	core.Walk(expr, func(e core.Expr) bool {
		if found {
			return false
		}
		switch e := e.(type) {
		case *core.Lambda:
			return false
		case *core.If:
			found = w.leadsTo(e.Cond, in) || w.leadsTo(e.Then, in) && w.leadsTo(e.Else, in)
			return false
		case *core.Match:
			found = w.leadsTo(e.Scrutinee, in) ||
				!slices.ContainsFunc(e.Arms, func(arm core.Arm) bool { return !w.leadsTo(arm.Body, in) })
			return false
		case *core.Let:
			for _, b := range e.Group.Bindings {
				found = found || !b.PerUse && w.leadsTo(b.Body, in) // otherwise each use works it out
			}
			found = found || w.leadsTo(e.Body, in)
			return false
		case *core.Var:
			found = w.mentions(e, in)
		}
		return !found
	})
	return found
}

// mentions reports whether evaluating a name is certain to work out the target.
func (w *working) mentions(v *core.Var, in *surroundings) bool {
	next := use{}
	if v.Sym.Kind == symbol.Method {
		evidence := v.Evidence[0]
		for {
			own, ok := evidence.(core.Given)
			if !ok {
				break
			}
			i := -1
			if in != nil {
				i = slices.Index(in.constraints, own.Constraint)
			}
			if i < 0 {
				return false
			}
			evidence, in = in.evidence[i], in.outer
		}
		by, ok := evidence.(*core.ByImpl)
		if !ok {
			return false
		}
		next = use{methodIn(by.Impl, v.Sym), w.surroundings(by, by.Impl.Scheme.Constraints, by.Needs, in)}
	} else if d := w.tc.definitionTree(v.Sym); d != nil && (d.PerUse || !w.target.PerUse) {
		// The target is a constant if it is not PerUse. If a method is the target, a constant in
		// between needs itself too, and that has an error of its own
		next = use{d, w.surroundings(v, d.Scheme.Constraints, v.Evidence, in)}
	}
	if next.body == nil || !w.isWorkedOut(next.body) {
		return false
	}
	if next.body == w.target {
		return true
	}
	if known, ok := w.seen[next]; ok || len(w.seen) == maxSteps {
		return known
	}
	w.seen[next] = false // while it is not known
	w.seen[next] = w.leadsTo(next.body.Body, next.in)
	return w.seen[next]
}

func methodIn(impl *core.Impl, method *symbol.Symbol) *core.Binding {
	return impl.Methods[slices.IndexFunc(impl.Methods, func(b *core.Binding) bool { return b.Sym == method })]
}

// definitionTree returns a definition at top level, or nil for any other name.
func (tc *checker) definitionTree(s *symbol.Symbol) *core.Binding {
	if d := tc.definitionOf[s]; d != nil {
		return d.tree
	}
	return tc.trees[s]
}

// isWorkedOut reports whether something is certain to be evaluated where it is mentioned.
func (w *working) isWorkedOut(b *core.Binding) bool {
	return parametersOf(b) == 0 && w.missing(b) == 0
}

func parametersOf(b *core.Binding) int {
	n := 0
	for lambda, ok := b.Body.(*core.Lambda); ok; lambda, ok = lambda.Body.(*core.Lambda) {
		n++
	}
	return n
}

// missing returns how many more arguments something without parameters can take, because it is
// written as a known function that lacks them. The backends make a function of that (missing
// in package ir). If it depends on what is not known here, this is the highest number.
func (w *working) missing(b *core.Binding) int {
	if !b.PerUse {
		return 0 // a constant
	}
	if n, ok := w.takes[b]; ok {
		return n
	}
	w.takes[b] = arity(b.Body.Type()) // while it is not known
	args, body := 0, b.Body
	for app, ok := body.(*core.App); ok; app, ok = body.(*core.App) {
		switch arg := app.Arg.(type) {
		case *core.Int, *core.Float, *core.String, *core.Bool, *core.Unit:
		case *core.Var:
			if arg.Sym.Kind == symbol.Method && w.takenBy(arg) == 0 {
				w.takes[b] = 0
				return 0
			}
			if d := w.tc.definitionTree(arg.Sym); d != nil && d.PerUse && w.isWorkedOut(d) {
				w.takes[b] = 0
				return 0
			}
		default:
			w.takes[b] = 0
			return 0
		}
		args, body = args+1, app.Func
	}
	n := 0
	if head, ok := body.(*core.Var); ok {
		n = max(0, min(w.takenBy(head)-args, arity(b.Body.Type())))
	}
	w.takes[b] = n
	return n
}

// takenBy returns how many arguments a name takes at once, or the highest number that it can
// be.
func (w *working) takenBy(v *core.Var) int {
	var b *core.Binding
	if v.Sym.Kind != symbol.Method {
		b = w.tc.definitionTree(v.Sym)
	} else if by, ok := v.Evidence[0].(*core.ByImpl); ok {
		b = methodIn(by.Impl, v.Sym)
	}
	switch {
	case b == nil:
		return arity(v.Type())
	case parametersOf(b) == 0:
		return w.missing(b)
	case v.Sym.Kind != symbol.Method:
		return parametersOf(b)
	}
	return arity(v.Type()) // a method with some parameters can take more
}
