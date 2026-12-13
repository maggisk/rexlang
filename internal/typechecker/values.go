package typechecker

import (
	"slices"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// This file says what happens when a constant is worked out. That decides how
// general its type can be.
//
// If the type of a constant keeps a constraint, as in describe : Show a => a ->
// String, then it has no value before it is known which impls a use has. So it is
// worked out again for each use (core.Binding.PerUse), and whatever it does happens
// again. In
//
//	greet =
//	    let name = readLine "name? "
//	    in \x -> println (name ++ show x)
//
// nobody expects a question for each greeting. So without a signature, a constant only
// keeps a constraint if working it out does nothing that could happen twice (see
// doesNothing). Any other constant has one value and one type, which its uses decide. A
// signature can still ask for the other meaning.
//
// Constants that can create actors have rules of their own. See cells.go.

// mention says what happens if a name is given some arguments, which are written next
// to it and do nothing themselves. head is an ast.Var or an ast.TypeMember.
type mention func(head ast.Expr, args int) bool

// isBuilt reports whether an expression only puts together what is there already:
// functions, literals, lists, records and names. harmless decides about the names.
func isBuilt(expr ast.Expr, harmless mention) bool {
	other := func(e ast.Expr) bool { return !isBuilt(e, harmless) }
	switch e := expr.(type) {
	case ast.Fun, ast.IntLit, ast.FloatLit, ast.StringLit, ast.BoolLit, ast.UnitLit:
		return true
	case ast.Var, ast.TypeMember:
		return harmless(e, 0)
	case ast.ListLit:
		return !slices.ContainsFunc(e.Items, other)
	case ast.TupleLit:
		return !slices.ContainsFunc(e.Items, other)
	case ast.RecordCreate:
		return !slices.ContainsFunc(e.Fields, func(f ast.RecordFieldExpr) bool { return other(f.Value) })
	case ast.App:
		for args := 1; ; args++ {
			if other(e.Arg) {
				return false
			}
			switch f := e.Func.(type) {
			case ast.App:
				e = f
			case ast.Var, ast.TypeMember:
				return harmless(f, args)
			default:
				return false
			}
		}
	}
	return false
}

// doesNothing reports whether evaluating an expression has no effect, so that it makes
// no difference how often that happens. Apart from values, these are calls that lack
// arguments: of a definition that has more parameters, of an external, or of a method.
//
// An impl of a method can do something before it has all its arguments. That is left
// out of account: it is how methods like pretty 1 become functions.
func (tc *checker) doesNothing(expr ast.Expr) bool {
	return isBuilt(expr, func(head ast.Expr, args int) bool {
		v, ok := head.(ast.Var)
		if !ok {
			method, err := tc.methodOf(head.(ast.TypeMember))
			return err == nil && args < arity(method.scheme.Ty)
		}
		b := tc.lookup(v.Sym)
		switch v.Sym.Kind {
		case symbol.Constructor:
			return true
		case symbol.Method, symbol.External, symbol.Builtin:
			takes := arity(b.scheme.Ty)
			return args < takes || args == 0 && v.Sym.Kind == symbol.External
		}
		if d := tc.definitionOf[v.Sym]; b == nil && d != nil {
			// An unsigned definition that was not looked at yet, in the body of a signed one
			return args < d.parameters() || args == 0
		}
		if b == nil {
			return args == 0 // a parameter
		}
		return args < b.parameters || args == 0 && (b.parameters > 0 || tc.isQuiet(b))
	})
}

// isQuiet reports whether mentioning a constant does nothing. If it has constraints,
// that works it out. Without a signature, it only has them if that does nothing.
func (tc *checker) isQuiet(b *binding) bool {
	if b.body != nil {
		body := b.body
		b.body, b.repeats = nil, len(b.scheme.Constraints) > 0 && !tc.doesNothing(body)
	}
	return !b.repeats
}

// arity returns how many arguments a function of a type takes, as far as the type
// shows.
func arity(ty types.Type) int {
	for n := 0; ; n++ {
		_, result, ok := types.SplitFun(ty)
		if !ok {
			return n
		}
		ty = result
	}
}

// parameters returns how many parameters a definition has in the source.
func (d *definition) parameters() int {
	n := 0
	for body, ok := d.body.(ast.Fun); ok; body, ok = body.Body.(ast.Fun) {
		n++
	}
	return n
}

// heldBack is a constant of which some type variables did not become general.
type heldBack struct {
	def   *definition
	local bool
	cells bool // it can create actors
	// The variables, and the type that it would have otherwise. A signature can ask
	// for that
	vars    []types.Type
	general types.Scheme
}

// keepOneType finds the variables in the type of a definition that must not become
// general, although they belong to it alone, because all its uses share one value.
func (tc *checker) keepOneType(d *definition, ty types.Type) {
	if d.parameters() > 0 {
		return
	}
	cells := tc.cells != nil && !tc.isValue(d.body)
	if !cells && tc.doesNothing(d.body) {
		return
	}
	d.hasOneType = true
	var held []types.Type
	general := tc.generalForm(ty)
	for _, v := range unknowns(ty) {
		if v.Rigid == "" && v.Level > tc.level && len(v.Traits) > 0 {
			held = append(held, v)
			tc.lower(v, tc.level)
		}
	}
	if len(held) > 0 {
		tc.held = append(tc.held, &heldBack{d, tc.level > 0, cells, held, general})
	}
	if cells {
		for v := range tc.accepted(ty) {
			tc.lower(v, tc.level)
		}
	}
}

// generalForm returns a type as it would be if all variables of the current definition
// became type parameters. It changes nothing.
func (tc *checker) generalForm(ty types.Type) types.Scheme {
	scheme := types.Scheme{}
	params := map[*types.Var]*types.Param{}
	scheme.Ty = types.Map(ty, func(leaf types.Type) types.Type {
		v, ok := leaf.(*types.Var)
		if !ok || v.Rigid != "" || v.Level <= tc.level {
			return leaf
		}
		if params[v] == nil {
			params[v] = &types.Param{}
			scheme.Params = append(scheme.Params, params[v])
			for _, trait := range slices.SortedFunc(slices.Values(v.Traits), compareSymbols) {
				scheme.Constraints = append(scheme.Constraints, types.Constraint{Trait: trait, Param: params[v]})
			}
		}
		return params[v]
	})
	return scheme
}
