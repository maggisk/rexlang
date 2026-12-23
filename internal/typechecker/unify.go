package typechecker

import (
	"slices"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// clash says why two types cannot be equal, or why a type lacks a trait.
type clash struct {
	kind  clashKind
	a, b  types.Type     // the parts that differ
	trait *symbol.Symbol // for missingInstance
	of    *types.Var     // the same, if the type was not known when something asked for the trait
}

type clashKind int

const (
	different       clashKind = iota // a and b are different types
	infinite                         // b contains a
	tooGeneral                       // a is a rigid variable, b something else
	outlives                         // a belongs to something that exists longer than the rigid variable b
	missingInstance                  // a has no instance of the trait
)

// change is what attempt needs to undo.
type change struct {
	v      *types.Var
	before types.Var
}

func (tc *checker) record(v *types.Var) {
	if tc.trying {
		tc.trail = append(tc.trail, change{v, *v})
	}
}

// attempt is like unify, but leaves everything as it was when it fails.
func (tc *checker) attempt(a, b types.Type) *clash {
	numbers, required := len(tc.numbers), len(tc.required)
	tc.trying, tc.trail = true, tc.trail[:0]
	c := tc.unify(a, b)
	tc.trying = false
	if c != nil {
		for _, ch := range slices.Backward(tc.trail) {
			*ch.v = ch.before
		}
		tc.numbers = tc.numbers[:numbers]
		tc.required = tc.required[:required]
	}
	return c
}

// prune returns what a type is at the outside: never a variable that is known.
// It shortens the way there for the next time.
func (tc *checker) prune(ty types.Type) types.Type {
	end := types.Prune(ty)
	for {
		v, ok := ty.(*types.Var)
		if !ok || v.Is == nil {
			return end
		}
		ty = v.Is
		if next, ok := ty.(*types.Var); ok && next.Is != nil {
			tc.record(v)
			v.Is = end
		}
	}
}

// unify makes two types equal by working out variables in them. It returns nil
// when that succeeds.
func (tc *checker) unify(a, b types.Type) *clash {
	a, b = tc.prune(a), tc.prune(b)
	if v, ok := a.(*types.Var); ok {
		if a == b {
			return nil
		}
		if v.Rigid == "" {
			return tc.solve(v, b)
		}
	}
	if v, ok := b.(*types.Var); ok && v.Rigid == "" {
		return tc.solve(v, a)
	}
	if _, ok := a.(*types.Var); ok {
		return &clash{kind: tooGeneral, a: a, b: b}
	}
	if _, ok := b.(*types.Var); ok {
		return &clash{kind: tooGeneral, a: b, b: a}
	}
	x, okA := a.(types.TCon)
	y, okB := b.(types.TCon)
	if !okA || !okB {
		if a == b { // the same type parameter
			return nil
		}
		return &clash{kind: different, a: a, b: b}
	}
	if x.Sym != y.Sym || len(x.Args) != len(y.Args) {
		return &clash{kind: different, a: a, b: b}
	}
	for i := range x.Args {
		if c := tc.unify(x.Args[i], y.Args[i]); c != nil {
			return c
		}
	}
	return nil
}

// solve decides what a variable stands for. ty is pruned and not v itself.
func (tc *checker) solve(v *types.Var, ty types.Type) *clash {
	if c := tc.reach(v, ty); c != nil {
		return c
	}
	tc.record(v)
	v.Is = ty
	for _, trait := range v.Traits {
		if c := tc.require(trait, ty); c != nil {
			if c.kind == missingInstance && c.of == nil {
				c.of = v
			}
			return c
		}
	}
	return nil
}

// reach checks that a variable may stand for a type, and makes the variables in
// the type live as long as the variable does.
func (tc *checker) reach(v *types.Var, ty types.Type) *clash {
	switch t := tc.prune(ty).(type) {
	case *types.Var:
		if t == v {
			return &clash{kind: infinite, a: v, b: v}
		}
		if t.Level > v.Level {
			if t.Rigid != "" {
				return &clash{kind: outlives, a: v, b: t}
			}
			tc.record(t)
			t.Level = v.Level
		}
	case types.TCon:
		for _, arg := range t.Args {
			if c := tc.reach(v, arg); c != nil {
				if c.kind == infinite {
					c.b = ty
				}
				return c
			}
		}
	}
	return nil
}

// lower makes the variables in a type belong to an outer level.
func (tc *checker) lower(ty types.Type, level int32) {
	switch t := tc.prune(ty).(type) {
	case *types.Var:
		if t.Level > level && t.Rigid == "" {
			tc.record(t)
			t.Level = level
		}
	case types.TCon:
		for _, arg := range t.Args {
			tc.lower(arg, level)
		}
	}
}

// ---------------------------------------------------------------------------
// Traits
// ---------------------------------------------------------------------------

// require makes sure that a type has a trait. If the type is not known yet, the
// variable remembers the trait until it is. What an impl of this module needs
// of the type's arguments is settled later, see requirements.go.
func (tc *checker) require(trait *symbol.Symbol, ty types.Type) *clash {
	switch t := tc.prune(ty).(type) {
	case *types.Var:
		if slices.Contains(t.Traits, trait) {
			return nil
		}
		if t.Rigid != "" {
			tc.required = append(tc.required, requirement{trait: trait, ty: t, line: tc.line, at: tc.place})
			return nil
		}
		tc.record(t)
		t.Traits = append(slices.Clone(t.Traits), trait)
		if trait == symbol.Num {
			tc.numbers = append(tc.numbers, t)
		}
	case types.TCon:
		if t.Sym == symbol.Never && tc.noValueNeeds(trait) {
			return nil
		}
		inst := tc.instance(trait, t.Target())
		if inst == nil {
			return &clash{kind: missingInstance, trait: trait, a: t}
		}
		if inst.pending && tc.ownTree != nil {
			tc.settle(inst)
		}
		if inst.open() { // it can need more than is known yet
			tc.required = append(tc.required, requirement{trait: trait, ty: t, line: tc.line, at: tc.place})
		}
		for _, n := range inst.needs {
			if c := tc.require(n.trait, t.Args[n.argument]); c != nil {
				return c
			}
		}
	}
	return nil
}

// asked is a place where an operator or a string with ${...} needs a trait. If the type only
// becomes known later, and lacks the trait, this is the place to report.
type asked struct {
	trait *symbol.Symbol
	ty    types.Type
	line  int
	at    diag.Span
}

// ask requires a trait for the type of an expression.
func (tc *checker) ask(trait *symbol.Symbol, ty types.Type, e ast.Expr) *clash {
	tc.at(e)
	tc.asked = append(tc.asked, asked{trait, ty, tc.line, tc.place})
	return tc.require(trait, ty)
}

// askedAt returns where something asked for a trait of a variable, or 0.
func (tc *checker) askedAt(trait *symbol.Symbol, v *types.Var) (int, diag.Span) {
	var contains func(types.Type) bool
	contains = func(ty types.Type) bool {
		switch t := ty.(type) {
		case *types.Var:
			return t == v || t.Is != nil && contains(t.Is)
		case types.TCon:
			return slices.ContainsFunc(t.Args, contains)
		}
		return false
	}
	for _, a := range tc.asked {
		if v != nil && a.trait == trait && contains(a.ty) {
			return a.line, a.at
		}
	}
	return 0, diag.Span{}
}

// instantiate returns the type of a name at one use, and what its type
// parameters stand for there: new variables.
func (tc *checker) instantiate(b *binding) (types.Type, []types.Type) {
	if len(b.scheme.Params) == 0 {
		return b.scheme.Ty, nil
	}
	args := make([]types.Type, len(b.scheme.Params))
	for i := range args {
		v := tc.fresh()
		args[i] = v
		if b.open() {
			tc.required = append(tc.required, requirement{from: b.inside[i], ty: v, line: tc.line, at: tc.place})
		}
	}
	return tc.applied(b.scheme, args), args
}

// applied returns the type of a scheme with the given variables for its
// parameters. They get the constraints.
func (tc *checker) applied(s types.Scheme, args []types.Type) types.Type {
	for _, c := range s.Constraints {
		v, ok := args[slices.Index(s.Params, c.Param)].(*types.Var)
		if !ok {
			continue // a method of an impl, for which this is known
		}
		v.Traits = append(v.Traits, c.Trait)
		if c.Trait == symbol.Num && v.Rigid == "" {
			tc.numbers = append(tc.numbers, v)
		}
	}
	return types.Substitute(s.Ty, s.Params, args)
}
