package core

import (
	"errors"
	"fmt"
	"slices"

	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// Scope is what is known at one place of a program while something checks it: the
// tree here (see Verify), or what is made of it later.
type Scope struct {
	Locals map[*symbol.Symbol]types.Scheme
	// Module is the number of the module that this is in. It can use what is
	// declared there and in the modules before.
	Module int
	// InDerived says that this is in a derived impl. Only there evidence can refer to the impl
	// that shows a function.
	InDerived bool

	declared map[*symbol.Symbol]int // values, types and traits, by the number of the module
	schemes  map[*symbol.Symbol]types.Scheme
	types    map[*symbol.Symbol]*Type
	params   map[*types.Param]bool // those that stand for something here
	given    map[types.Constraint]bool
	owned    map[*types.Param]bool // those that belong to something already
	traits   map[*symbol.Symbol]*Trait
	impls    map[implKey]*Impl
	implAt   map[*Impl]int  // the number of the module
	proved   map[proof]bool // in this scope
}

// proof is a piece of evidence together with what it was found to prove. A type
// with arguments is told apart by where those are in memory.
type proof struct {
	by    *ByImpl
	trait *symbol.Symbol
	of    *symbol.Symbol
	args  *types.Type
}

type implKey struct {
	trait  *symbol.Symbol
	target types.Target
}

// NewScope returns the scope outside of all definitions of a program.
func NewScope(p *Program) *Scope {
	s := &Scope{
		Locals:   map[*symbol.Symbol]types.Scheme{},
		declared: map[*symbol.Symbol]int{},
		schemes:  map[*symbol.Symbol]types.Scheme{},
		types:    map[*symbol.Symbol]*Type{},
		params:   map[*types.Param]bool{},
		given:    map[types.Constraint]bool{},
		owned:    map[*types.Param]bool{},
		traits:   map[*symbol.Symbol]*Trait{},
		impls:    map[implKey]*Impl{},
		implAt:   map[*Impl]int{},
		proved:   map[proof]bool{},
	}
	for i, m := range p.Modules {
		m.declared(func(value *symbol.Symbol, scheme types.Scheme) {
			s.declared[value] = i
			s.schemes[value] = scheme
		})
		for _, t := range m.Types {
			s.declared[t.Sym] = i
			s.types[t.Sym] = t
		}
		for _, t := range m.Traits {
			s.declared[t.Sym] = i
			s.traits[t.Sym] = t
		}
		for _, step := range m.Steps {
			if step.Impl != nil {
				s.impls[implKey{step.Impl.Trait, step.Impl.Target}] = step.Impl
				s.implAt[step.Impl] = i
			}
		}
	}
	return s
}

// Declared checks that something is built into the language, or is declared in this
// module or one before it.
func (s *Scope) Declared(sym *symbol.Symbol) error {
	if sym.Module == nil {
		return nil
	}
	if at, ok := s.declared[sym]; !ok || at > s.Module {
		return fmt.Errorf("%s is not declared here or in a module before this one", sym.Qualified())
	}
	return nil
}

// Lookup returns the type of a name.
func (s *Scope) Lookup(sym *symbol.Symbol) (types.Scheme, error) {
	if sym == nil {
		return types.Scheme{}, errors.New("a name without a symbol")
	}
	if sym.Kind == symbol.Local {
		scheme, ok := s.Locals[sym]
		if !ok {
			return scheme, fmt.Errorf("the variable %s is not in scope", sym.Name)
		}
		return scheme, nil
	}
	if scheme, ok := s.schemes[sym]; ok {
		return scheme, s.Declared(sym)
	}
	if scheme, ok := Builtins[sym]; ok {
		return scheme, nil
	}
	return types.Scheme{}, fmt.Errorf("%s is not defined", sym.Qualified())
}

// Own notes that type parameters belong to something. That can only be one thing.
func (s *Scope) Own(params []*types.Param) error {
	for _, p := range params {
		if s.owned[p] {
			return fmt.Errorf("the type parameter %s belongs to something else too", show(p)[0])
		}
		s.owned[p] = true
	}
	return nil
}

// Enter brings type parameters and constraints into scope, until the result is
// called.
func (s *Scope) Enter(params []*types.Param, constraints []types.Constraint) (leave func()) {
	for _, p := range params {
		s.params[p] = true
	}
	for _, c := range constraints {
		s.given[c] = true
	}
	return func() {
		clear(s.proved)
		for _, p := range params {
			delete(s.params, p)
		}
		for _, c := range constraints {
			delete(s.given, c)
		}
	}
}

// Type returns the declaration of a type, or nil for a built-in one.
func (s *Scope) Type(sym *symbol.Symbol) *Type { return s.types[sym] }

// HasCtors checks that the values of a type are made with constructors that can be told apart: it
// is a declared type, no record and no external type, with at least one.
func (s *Scope) HasCtors(ty types.Type) error {
	con, _ := ty.(types.TCon)
	if info := s.Type(con.Sym); info == nil || info.Record || len(info.Ctors) == 0 {
		return fmt.Errorf("the values of type %s have no constructors", show(ty)[0])
	}
	return nil
}

// Trait returns a trait, or nil for Num.
func (s *Scope) Trait(trait *symbol.Symbol) (*Trait, error) {
	if t := s.traits[trait]; t != nil || trait == symbol.Num {
		return t, s.Declared(trait)
	}
	return nil, fmt.Errorf("the program has no trait %s", trait.Qualified())
}

// Impl returns the impl of a trait for a type, or nil.
func (s *Scope) Impl(trait *symbol.Symbol, target types.Target) *Impl {
	return s.impls[implKey{trait, target}]
}

// builtinTypes has the number of arguments of the types without a declaration.
var builtinTypes = map[*symbol.Symbol]int{
	symbol.Int: 0, symbol.Float: 0, symbol.String: 0, symbol.Bool: 0, symbol.Unit: 0, symbol.Never: 0,
	symbol.List: 1, symbol.Fun: 2,
}

// Valid checks that a type is finished and makes sense here: it consists of types
// of the program with the right number of arguments, and of type parameters that
// are in scope.
func (s *Scope) Valid(ty types.Type) error {
	switch t := ty.(type) {
	case *types.Param:
		if !s.params[t] {
			return fmt.Errorf("the type parameter %s does not stand for anything here", show(ty)[0])
		}
		return nil
	case types.TCon:
		want, ok := builtinTypes[t.Sym]
		if t.Sym == symbol.Tuple {
			want, ok = max(len(t.Args), 2), true
		} else if info := s.Type(t.Sym); info != nil {
			want, ok = len(info.Params), true
		}
		if !ok {
			return fmt.Errorf("the program has no type %s", t.Sym.Qualified())
		}
		if want != len(t.Args) {
			return fmt.Errorf("the type %s has %d arguments", t.Sym.Name, len(t.Args))
		}
		for _, arg := range t.Args {
			if err := s.Valid(arg); err != nil {
				return err
			}
		}
		return s.Declared(t.Sym)
	case *types.Var:
		return errors.New("inference left a variable in a type")
	}
	return fmt.Errorf("%T is no type", ty)
}

// Equal reports whether two types are the same.
func Equal(a, b types.Type) bool {
	x, isCon := a.(types.TCon)
	y, ok := b.(types.TCon)
	if !isCon || !ok {
		return isCon == ok && a == b
	}
	return x.Sym == y.Sym && slices.EqualFunc(x.Args, y.Args, Equal)
}

// Use returns the type of something general at one use. It checks that there is a
// type for each parameter, and evidence for each constraint.
func (s *Scope) Use(scheme types.Scheme, args []types.Type, evidence []Evidence) (types.Type, error) {
	if len(args) != len(scheme.Params) {
		return nil, fmt.Errorf("%d types for %d parameters", len(args), len(scheme.Params))
	}
	for _, arg := range args {
		if err := s.Valid(arg); err != nil {
			return nil, err
		}
	}
	if len(evidence) != len(scheme.Constraints) {
		return nil, fmt.Errorf("%d pieces of evidence for %d constraints", len(evidence), len(scheme.Constraints))
	}
	for i, c := range scheme.Constraints {
		param := slices.Index(scheme.Params, c.Param)
		if param < 0 {
			return nil, errors.New("a constraint about a parameter that it does not have")
		}
		if err := s.Proves(evidence[i], c.Trait, args[param]); err != nil {
			return nil, err
		}
	}
	return types.Substitute(scheme.Ty, scheme.Params, args), nil
}

// Proves checks that evidence shows that a type has a trait.
func (s *Scope) Proves(evidence Evidence, trait *symbol.Symbol, ty types.Type) error {
	claim := func(format string, args ...any) error {
		return fmt.Errorf("evidence for %s (%s): %s", trait.Name, show(ty)[0], fmt.Sprintf(format, args...))
	}
	switch e := evidence.(type) {
	case nil:
		return claim("there is none")
	case *ByImpl:
		if e.Impl == nil || s.Impl(e.Impl.Trait, e.Impl.Target) != e.Impl {
			return claim("the impl is not in the program")
		}
		if e.Impl.Trait != trait {
			return claim("this is an impl of %s", e.Impl.Trait.Name)
		}
		if s.implAt[e.Impl] > s.Module {
			return claim("the impl is in a module after this one")
		}
		if e.Impl.Target.Type == symbol.Fun && !s.InDerived {
			return claim("the impl for functions is only there for derived impls")
		}
		known := proof{by: e, trait: trait}
		if con, ok := ty.(types.TCon); ok && len(con.Args) > 0 {
			known.of, known.args = con.Sym, &con.Args[0]
			if s.proved[known] {
				return nil
			}
		}
		of, err := s.Use(e.Impl.Scheme, e.Types, e.Needs)
		if err != nil {
			return claim("impl %s %s: %v", trait.Name, e.Impl.Target, err)
		}
		if !Equal(of, ty) {
			return claim("this is an impl for %s", show(of)[0])
		}
		if known.args != nil {
			s.proved[known] = true
		}
	case Given:
		if !s.given[e.Constraint] {
			return claim("nothing around this has the constraint %s %s", e.Trait.Name, show(e.Param)[0])
		}
		if e.Trait != trait || ty != types.Type(e.Param) {
			return claim("this is the constraint %s %s", e.Trait.Name, show(e.Param)[0])
		}
	case Number:
		if trait != symbol.Num {
			return claim("this only says that it is a number")
		}
		if e.Type != symbol.Int && e.Type != symbol.Float || !Equal(ty, types.TCon{Sym: e.Type}) {
			return claim("%s", e.Type.Name)
		}
	case NoValue:
		t, err := s.Trait(trait)
		if err != nil || t == nil || e.Trait != trait || !Equal(ty, types.TNever) {
			return claim("this says that no value has %s", e.Trait.Name)
		}
		if !t.TakesValue() {
			return claim("a method of the trait can run without a value of the type")
		}
	default:
		return claim("unknown evidence %T", evidence)
	}
	return nil
}
