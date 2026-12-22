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
// An impl of a method can do something before it has all its arguments, as in
//
//	pretty n =
//	    let _ = println "once?"
//	    in \x -> ...
//
// Then pretty 1 does something if this impl is known here, whatever the type is. Other
// modules can have such an impl too, and then it happens for each use.
func (tc *checker) doesNothing(expr ast.Expr) bool {
	return isBuilt(expr, func(head ast.Expr, args int) bool {
		v, ok := head.(ast.Var)
		if !ok {
			method, isDecode, err := tc.methodOf(head.(ast.TypeMember))
			return err == nil && !isDecode && args < tc.takes(method.sym, method.scheme.Ty)
		}
		b := tc.lookup(v.Sym)
		switch v.Sym.Kind {
		case symbol.Constructor:
			return true
		case symbol.Method:
			return args < tc.takes(v.Sym, b.scheme.Ty)
		case symbol.External, symbol.Builtin:
			return args == 0 || args < arity(b.scheme.Ty)
		}
		if d := tc.definitionOf[v.Sym]; b == nil && d != nil { // not inferred yet
			return args == 0 || args < d.parameters()
		}
		if args > 0 {
			return b != nil && args < b.parameters // otherwise a parameter, or a constant that is a function
		}
		// A constant with constraints is worked out here, with impls that its own
		// module may not have known
		return b == nil || !b.repeats && !slices.ContainsFunc(b.scheme.Constraints, func(c types.Constraint) bool { return tc.hasEarly(c.Trait) })
	})
}

// takes returns how many arguments a method can be given until some impl that is known
// here does something.
func (tc *checker) takes(method *symbol.Symbol, ty types.Type) int {
	if args, ok := tc.early[method]; ok {
		return args
	}
	return arity(ty)
}

// hasEarly reports whether a trait has an impl that does something before a method has
// all its arguments.
func (tc *checker) hasEarly(trait *symbol.Symbol) bool {
	for method := range tc.early {
		if method.Owner == trait {
			return true
		}
	}
	return false
}

// findEarly finds the methods of the module's impls that do something before they have
// all their arguments, and the constants with a signature that do something each time
// that they are worked out. They can mention each other, so it repeats until there are
// no more of them.
func (tc *checker) findEarly() {
	for more := true; more; {
		more = false
		for _, d := range tc.definitions {
			if b := tc.bindings[d.sym]; b != nil && d.parameters() == 0 && len(b.scheme.Constraints) > 0 && !b.repeats && !tc.doesNothing(d.body) {
				b.repeats, more = true, true
			}
		}
		for _, inst := range tc.impls {
			for _, m := range inst.decl.Methods {
				method, _ := inst.trait.method(m.Name)
				args, all, body := 0, arity(method.scheme.Ty), m.Body
				for fun, ok := body.(ast.Fun); ok; fun, ok = body.(ast.Fun) {
					args, body = args+1, fun.Body
				}
				// Now it evaluates the body, which can be a function that needs more
				for args < all && tc.doesNothing(body) {
					args, body = args+1, ast.App{Func: body, Arg: ast.UnitLit{}}
				}
				if args < all && tc.noteEarly(method.sym, args) {
					more = true
				}
			}
		}
	}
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

// heldBack is a constant with a type that is not general because it needs traits. At top
// level, that can also be because it shares its type with another such constant, as in
// b = a. Then both need a signature to become general.
type heldBack struct {
	def   *definition
	needs []*symbol.Symbol
	cells bool // it can create actors
	in    int  // what it is or is in, see checker.current
}

// keepOneType finds the variables in the type of a definition that must not become
// general, although they belong to it alone, because all its uses share one value.
func (tc *checker) keepOneType(d *definition, ty types.Type) {
	if d.parameters() > 0 || tc.open[d.sym] {
		return
	}
	cells := tc.cells != nil && !tc.isValue(d.body)
	d.hasOneType = cells || !tc.doesNothing(d.body)
	var needs []*symbol.Symbol
	for _, v := range unknowns(ty) {
		if len(v.Traits) == 0 {
			continue
		}
		own := v.Level > tc.level
		if own && d.hasOneType {
			tc.lower(v, tc.level)
		} else if own || tc.level > 0 {
			continue // it is general, or the type of something else decides it
		}
		needs = append(needs, v.Traits...)
	}
	if len(needs) > 0 {
		tc.held = append(tc.held, heldBack{d, needs, cells, tc.current})
	}
	if cells {
		for v := range tc.accepted(ty) {
			tc.lower(v, tc.level)
		}
	}
}
