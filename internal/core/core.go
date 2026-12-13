// Package core is a program after the type checker: a tree in which every name is a
// symbol, every expression has its final type, and every use of something that
// needs a trait says where that comes from.
//
// # Types
//
// A type in the tree consists of types.TCon and *types.Param, never of variables
// that inference left. A type parameter belongs to one binding, impl, method,
// external or type declaration, and only occurs inside of it. What nothing in the
// program decides is symbol.Never, a type without values: the [] in show [] is a
// list of it.
//
// # Generalized bindings and evidence
//
// The Scheme of a binding lists its type parameters and its constraints, both in a
// fixed order. A Var that mentions it has one type for each parameter and one
// piece of Evidence for each constraint, in the same order. So with
//
//	label : (Ord a, Show b) => a -> b -> String
//
// the use label 1 [x], inside of something with the constraint Show c for the type
// of x, is
//
//	Var{Sym: label, Types: [Int, List c], Evidence: [
//		ByImpl{Impl: Ord Int},
//		ByImpl{Impl: Show (List a), Types: [c], Needs: [Given{Show c}]},
//	]}
//
// The same holds for the methods of a trait. Their first parameter is the type that
// the impl is for and their first constraint is the trait itself, so the first
// piece of evidence says which impl runs. Constraints that a method has besides
// come after it.
//
// # What the source has and the tree does not
//
//   - let (a, b) = e in x is a match with one arm
//   - a && b and a || b are ifs
//   - a tagged template applies the tag to two lists
//   - Type:member is a Var like others, with ByType set
//   - let rec with parts that do not use each other is several lets
//   - the steps of a test are nested lets
//   - top-level patterns are several bindings already in the syntax tree
//
// Files:
//
//	core.go        programs, declarations and evidence
//	expr.go        expressions and patterns
//	verify.go      checks that a tree makes sense, in tests
//	scope.go       what verify.go knows at one place: names, types, evidence
//	print.go       a text of a tree, for tests and for debugging
//	specialize.go  makes local definitions as specific as their uses
package core

import (
	"github.com/maggisk/rexlang/internal/modules"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// Program is a program that was checked.
type Program struct {
	Modules []*Module // each after those that it imports
	Entries []*Module
	// Start mentions the main that the program starts with, as a function from
	// List String to Int. It is nil if no main was asked for.
	Start *Var

	// What the modules declare, once somebody asked for it. It has indexed modules
	schemes map[*symbol.Symbol]types.Scheme
	types   map[*symbol.Symbol]*Type
	traits  map[*symbol.Symbol]*Trait
	indexed int
}

func (p *Program) index() {
	if p.schemes == nil {
		p.schemes, p.types, p.traits = map[*symbol.Symbol]types.Scheme{}, map[*symbol.Symbol]*Type{}, map[*symbol.Symbol]*Trait{}
	}
	for ; p.indexed < len(p.Modules); p.indexed++ {
		m := p.Modules[p.indexed]
		m.declared(func(s *symbol.Symbol, scheme types.Scheme) { p.schemes[s] = scheme })
		for _, t := range m.Types {
			p.types[t.Sym] = t
		}
		for _, t := range m.Traits {
			p.traits[t.Sym] = t
		}
	}
}

// SchemeOf returns the type of what a module defines at top level, or of what is
// built into the language.
func (p *Program) SchemeOf(s *symbol.Symbol) types.Scheme {
	p.index()
	if scheme, ok := p.schemes[s]; ok {
		return scheme
	}
	return Builtins[s]
}

// TypeOf returns the declaration of a type, or nil for a built-in one.
func (p *Program) TypeOf(s *symbol.Symbol) *Type {
	p.index()
	return p.types[s]
}

// TraitOf returns the declaration of a trait, or nil for Num. Every impl of it has the
// methods in the same order.
func (p *Program) TraitOf(s *symbol.Symbol) *Trait {
	p.index()
	return p.traits[s]
}

// Module is a module of the program.
type Module struct {
	ID     *symbol.Module
	Source *modules.Module

	Types     []*Type
	Traits    []*Trait
	Externals []*External
	// Steps are the definitions and impls, each after the definitions that it mentions. A
	// constant comes after all constants that it needs to be evaluated, also through
	// functions and through the impls that evidence refers to. No constant needs itself.
	Steps []Step
	Tests []*Test // only of an entry module
}

// declared calls visit for everything with a name that an expression can mention.
func (m *Module) declared(visit func(*symbol.Symbol, types.Scheme)) {
	for _, t := range m.Types {
		for _, c := range t.Ctors {
			visit(c.Sym, t.scheme(c))
		}
	}
	for _, t := range m.Traits {
		for _, method := range t.Methods {
			visit(method.Sym, method.Scheme)
		}
	}
	for _, e := range m.Externals {
		visit(e.Sym, e.Scheme)
	}
	for _, step := range m.Steps {
		if step.Group != nil {
			for _, b := range step.Group.Bindings {
				visit(b.Sym, b.Scheme)
			}
		}
	}
}

// Type is a declared type. Aliases are not in the tree.
type Type struct {
	Sym      *symbol.Symbol
	Params   []*types.Param
	Ctors    []*Ctor // of a record exactly one
	Record   bool
	External bool // values come from the host language
}

// Ctor is a constructor. Args is in terms of the Params of its type.
type Ctor struct {
	Sym    *symbol.Symbol
	Args   []types.Type
	Fields []string // the names of Args, for a record
}

// scheme returns the type of a constructor as a function.
func (t *Type) scheme(c *Ctor) types.Scheme {
	args := make([]types.Type, len(t.Params))
	for i, p := range t.Params {
		args[i] = p
	}
	var ty types.Type = types.TCon{Sym: t.Sym, Args: args}
	for i := len(c.Args) - 1; i >= 0; i-- {
		ty = types.TFun(c.Args[i], ty)
	}
	return types.Scheme{Params: t.Params, Ty: ty}
}

// Field returns the type of a record's field, given the type arguments of the
// record, or nil if it has no such field.
func (t *Type) Field(name string, args []types.Type) types.Type {
	if t.Record && len(args) == len(t.Params) {
		for i, f := range t.Ctors[0].Fields {
			if f == name {
				return types.Substitute(t.Ctors[0].Args[i], t.Params, args)
			}
		}
	}
	return nil
}

// Trait is a declared trait. Num is not among them: it has no methods, and its
// evidence is a Number.
type Trait struct {
	Sym     *symbol.Symbol
	Methods []*Method
}

// Method is a method of a trait. Params[0] of its scheme stands for the type that
// an impl is for, and Constraints[0] says that it has the trait. The other
// constraints are about the other parameters.
//
// A signature in a trait can also ask for another trait of the type itself. That
// is checked where the method is used, but it is not here and there is no evidence
// for it, because an impl knows its type and finds what it needs on its own.
type Method struct {
	Sym    *symbol.Symbol
	Scheme types.Scheme
}

// External is something that the host language implements.
type External struct {
	Sym    *symbol.Symbol
	Scheme types.Scheme
}

// Step is either a group of definitions or an impl.
type Step struct {
	Group *Group
	Impl  *Impl
}

// Group is one definition, or several that use each other. Only functions can do
// that, so if Recursive is set, every Body is a Lambda. Otherwise there is one
// binding, which does not mention itself.
type Group struct {
	Bindings  []*Binding
	Recursive bool
}

// Binding is a definition, at top level or local: a name with a general type.
//
// Definitions that use each other without signatures are inferred together, and
// then have constraints on the same types. Nevertheless each has type parameters of
// its own, and mentions the others like anybody else, with types and evidence.
type Binding struct {
	Sym    *symbol.Symbol // if its name is _, nothing mentions it
	Scheme types.Scheme
	Body   Expr
	// PerUse says that there is no one value to keep: Body is evaluated for each
	// use, because it is no function but depends on the evidence of the use. An
	// example is empty : Ord a => Set a.
	//
	// If the binding has no signature and is no method, evaluating Body does nothing
	// that anybody could notice, apart from the time that it takes (see values.go in
	// package typechecker). With a signature, or as a method, it can do anything, and
	// does so for each use, but it starts no actors. Both can only be different with an
	// impl that the module of the binding does not know, if that does something before
	// its method has all arguments.
	PerUse bool
}

// Impl is an impl of a trait for a type with any arguments.
type Impl struct {
	Trait  *symbol.Symbol
	Target types.Target
	// Scheme.Ty is the type that it is for, with Scheme.Params as its arguments.
	// Scheme.Constraints is what the impl needs of them: showing a list takes
	// showing its elements.
	Scheme types.Scheme
	// Methods has one binding for each method of the trait, in the same order. Its
	// Sym is the method of the trait. Its scheme is that of the method for the type
	// of the impl: without the first parameter and the first constraint, and with
	// parameters of its own in place of the others, in the same order. Its body can
	// also use the parameters and constraints of the impl.
	//
	// PerUse is set for every method that is no function.
	Methods []*Binding
	Line    int
	Derived bool // the compiler made it (package derive). Then Line is where the type is
}

// Test is a test block.
type Test struct {
	Name string
	Line int
	Body Expr
}

// ---------------------------------------------------------------------------
// Evidence
// ---------------------------------------------------------------------------

// Evidence says why a type has a trait. There is never more than one impl for a
// trait and a type, so there is no choice involved. Nothing changes evidence after
// it was made, and the same piece can be in several places. Whatever walks through it
// should look at each *ByImpl once: written out, some evidence would be enormous.
//
// Evidence that says the same is often the same pointer, but not always. Whoever keeps
// something for each piece should not count on it, or compare what is in it.
type Evidence interface{ evidence() }

// ByImpl is an impl. Types is what its type parameters stand for, and Needs has
// evidence for each of its constraints.
type ByImpl struct {
	Impl  *Impl
	Types []types.Type
	Needs []Evidence
}

// Given is a constraint of an enclosing binding, impl or method of an impl. Its
// type parameter tells which: only that one has it.
type Given struct{ types.Constraint }

// Number says that Int or Float has Num.
type Number struct{ Type *symbol.Symbol }

// NoValue says that Never has a trait of which every method first takes a value of
// the type. Since there is none, no method can ever run. The program can still
// mention one, as in map show [].
type NoValue struct{ Trait *symbol.Symbol }

func (*ByImpl) evidence() {}
func (Given) evidence()   {}
func (Number) evidence()  {}
func (NoValue) evidence() {}

// TraitOf returns the trait that evidence is about.
func TraitOf(e Evidence) *symbol.Symbol {
	switch e := e.(type) {
	case *ByImpl:
		return e.Impl.Trait
	case Given:
		return e.Trait
	case Number:
		return symbol.Num
	case NoValue:
		return e.Trait
	}
	return nil
}

// TakesValue reports whether every method of the trait takes a value of the type
// as its first argument.
func (t *Trait) TakesValue() bool {
	for _, m := range t.Methods {
		if arg, _, ok := types.SplitFun(m.Scheme.Ty); !ok || arg != types.Type(m.Scheme.Params[0]) {
			return false
		}
	}
	return true
}

// Builtins gives the types of the functions that are built into the language.
var Builtins = func() map[*symbol.Symbol]types.Scheme {
	fromString := func() types.Scheme {
		a := &types.Param{Name: "a"}
		return types.Scheme{Params: []*types.Param{a}, Ty: types.TFun(types.TString, a)}
	}
	return map[*symbol.Symbol]types.Scheme{
		symbol.Not:       {Ty: types.TFun(types.TBool, types.TBool)},
		symbol.Error:     fromString(),
		symbol.Todo:      fromString(),
		symbol.ShowInt:   {Ty: types.TFun(types.TInt, types.TString)},
		symbol.ShowFloat: {Ty: types.TFun(types.TFloat, types.TString)},
	}
}()
