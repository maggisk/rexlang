package typechecker

import (
	"slices"

	"github.com/maggisk/rexlang/internal/types"
)

// clash says why two types cannot be equal, or why a type lacks a trait.
type clash struct {
	kind  clashKind
	a, b  types.Type // the parts that differ
	trait string     // for missingInstance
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
	if tc.trail != nil {
		*tc.trail = append(*tc.trail, change{v, *v})
	}
}

// attempt is like unify, but leaves everything as it was when it fails.
func (tc *checker) attempt(a, b types.Type) *clash {
	numbers, required := len(tc.numbers), len(tc.required)
	var trail []change
	tc.trail = &trail
	c := tc.unify(a, b)
	tc.trail = nil
	if c != nil {
		for _, ch := range slices.Backward(trail) {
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
		if a == b { // the same named variable
			return nil
		}
		return &clash{kind: different, a: a, b: b}
	}
	if x.Name != y.Name || len(x.Args) != len(y.Args) {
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
func (tc *checker) lower(ty types.Type, level int) {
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

// numTrait is the built-in trait of the types that arithmetic works on.
const numTrait = "Num"

// require makes sure that a type has a trait. If the type is not known yet, the
// variable remembers the trait until it is. What an impl of this module needs
// of the type's arguments is settled later, see requirements.go.
func (tc *checker) require(trait string, ty types.Type) *clash {
	switch t := tc.prune(ty).(type) {
	case *types.Var:
		if slices.Contains(t.Traits, trait) {
			return nil
		}
		if t.Rigid != "" {
			tc.required = append(tc.required, requirement{trait: trait, ty: t, line: tc.line})
			return nil
		}
		tc.record(t)
		t.Traits = append(slices.Clone(t.Traits), trait)
		if trait == numTrait {
			tc.numbers = append(tc.numbers, t)
		}
	case types.TCon:
		inst := tc.instances[instanceKey(trait, instanceName(t))]
		if inst == nil {
			return &clash{kind: missingInstance, trait: trait, a: t}
		}
		if inst.makesCells {
			tc.cells = true
		}
		if inst.open() {
			tc.required = append(tc.required, requirement{trait: trait, ty: t, line: tc.line})
			return nil
		}
		for _, n := range inst.needs {
			if n.argument >= len(t.Args) {
				continue // another type with the same name, see plan step 2
			}
			if c := tc.require(n.trait, t.Args[n.argument]); c != nil {
				return c
			}
		}
	}
	return nil
}

// instantiate returns the type of a name at one use, with new variables for
// those of its scheme.
func (tc *checker) instantiate(b *binding) types.Type {
	if len(b.scheme.Vars) == 0 {
		return b.scheme.Ty
	}
	vars := make(map[string]types.Type, len(b.scheme.Vars))
	for _, name := range b.scheme.Vars {
		v := tc.fresh()
		vars[name] = v
		if b.open {
			tc.required = append(tc.required, requirement{from: types.TVar{Name: name}, ty: v, line: tc.line})
		}
	}
	return tc.withVariables(b.scheme, vars)
}

// withVariables returns the type of a scheme with the given types for its
// variables, which are new variables.
func (tc *checker) withVariables(s types.Scheme, vars map[string]types.Type) types.Type {
	for _, c := range s.Constraints {
		v := vars[c.Var].(*types.Var)
		v.Traits = append(v.Traits, c.Trait)
		if c.Trait == numTrait && v.Rigid == "" {
			tc.numbers = append(tc.numbers, v)
		}
	}
	return types.Map(s.Ty, func(leaf types.Type) types.Type {
		if v, ok := leaf.(types.TVar); ok {
			if replacement, ok := vars[v.Name]; ok {
				return replacement
			}
		}
		return leaf
	})
}
