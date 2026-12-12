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
	err   error      // for brokenImpl
}

type clashKind int

const (
	different       clashKind = iota // a and b are different types
	infinite                         // b contains a
	tooGeneral                       // a is a rigid variable, b something else
	outlives                         // a belongs to something that exists longer than the rigid variable b
	missingInstance                  // a has no instance of the trait
	brokenImpl                       // an impl turned out to have an error: err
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

// attempt is like unify, but leaves both types as they were when it fails.
func (tc *checker) attempt(a, b types.Type) *clash {
	outer := tc.trail
	var trail []change
	tc.trail = &trail
	c := tc.unify(a, b)
	tc.trail = outer
	if c != nil {
		for _, ch := range slices.Backward(trail) {
			*ch.v = ch.before
		}
	} else if outer != nil {
		*outer = append(*outer, trail...)
	}
	return c
}

// unify makes two types equal by working out variables in them. It returns nil
// when that succeeds.
func (tc *checker) unify(a, b types.Type) *clash {
	a, b = types.Prune(a), types.Prune(b)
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
	switch t := types.Prune(ty).(type) {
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
	switch t := types.Prune(ty).(type) {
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

// missingTrait is a trait that a body needs of a type variable in its
// signature, although the signature does not say so.
type missingTrait struct {
	trait string
	v     *types.Var
}

// require makes sure that a type has a trait. If the type is not known yet, the
// variable remembers the trait until it is.
func (tc *checker) require(trait string, ty types.Type) *clash {
	switch t := types.Prune(ty).(type) {
	case *types.Var:
		if slices.Contains(t.Traits, trait) {
			return nil
		}
		if t.Rigid != "" {
			if m := (missingTrait{trait, t}); !slices.Contains(tc.missing, m) {
				tc.missing = append(tc.missing, m)
			}
			return nil
		}
		tc.record(t)
		t.Traits = append(slices.Clone(t.Traits), trait)
		if trait == numTrait {
			tc.numbers = append(tc.numbers, t)
		}
	case types.TCon:
		return tc.requireInstance(trait, t)
	}
	return nil
}

// instantiate returns the type of a scheme with new variables for its own.
func (tc *checker) instantiate(s types.Scheme) types.Type {
	if len(s.Vars) == 0 {
		return s.Ty
	}
	vars := make(map[string]types.Type, len(s.Vars))
	for _, name := range s.Vars {
		vars[name] = tc.fresh()
	}
	return tc.withVariables(s, vars)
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
