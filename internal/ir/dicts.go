package ir

import (
	"fmt"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// This file turns evidence into dictionaries.
//
// Written out, the evidence for a nested type can be exponentially large: showing a
// Box (Box (Box Int)) can need Show and Ord of what is in it, for which each needs both
// again. So every dictionary is made once. Two are the same if they are for the same impl
// and get the same dictionaries, whatever the types are called. Dictionaries that depend on
// nothing belong to the program. The others belong to the innermost function that has a
// constraint which they depend on.

// dicts holds all dictionaries of a program.
type dicts struct {
	made  []DictDef // those that depend on nothing, each after what it needs
	known map[string]*symbol.Symbol
	// The evidence that was seen already. Looking at it again could take forever
	seen  map[*core.ByImpl]*symbol.Symbol
	scope *dictScope // the function that is being lowered
	// The function that each dictionary belongs to which depends on something
	owner map[*symbol.Symbol]*dictScope
	ids   map[any]int
}

// dictScope is a function that has constraints.
type dictScope struct {
	outer *dictScope
	depth int
	given map[types.Constraint]*symbol.Symbol
	made  []DictDef
	known map[string]*symbol.Symbol
	seen  map[*core.ByImpl]*symbol.Symbol
}

func newDicts() *dicts {
	return &dicts{known: map[string]*symbol.Symbol{}, seen: map[*core.ByImpl]*symbol.Symbol{}, owner: map[*symbol.Symbol]*dictScope{}, ids: map[any]int{}}
}

func newDict(name string) *symbol.Symbol {
	return &symbol.Symbol{Name: name, Kind: symbol.Dictionary}
}

// param returns a dictionary for a constraint of a function.
func (d *dicts) param(c types.Constraint) *symbol.Symbol {
	return newDict(strings.TrimSuffix(c.Trait.Name+"_"+c.Param.Name, "_"))
}

// enter starts with a function that has constraints.
func (d *dicts) enter(params []DictParam) {
	s := &dictScope{outer: d.scope, depth: 1, given: map[types.Constraint]*symbol.Symbol{}, known: map[string]*symbol.Symbol{}, seen: map[*core.ByImpl]*symbol.Symbol{}}
	if d.scope != nil {
		s.depth = d.scope.depth + 1
	}
	for _, p := range params {
		s.given[p.Constraint] = p.Sym
		d.owner[p.Sym] = s
	}
	d.scope = s
}

// leave ends such a function. It returns its body with the dictionaries that it makes.
func (d *dicts) leave(body Expr) Expr {
	made := d.scope.made
	d.scope = d.scope.outer
	for _, def := range slices.Backward(made) { // each uses some of those before it
		if n := uses(body, def.Sym); n > 0 {
			body = place(body, def, n)
		}
	}
	return body
}

// of returns the dictionary that a piece of evidence becomes.
func (d *dicts) of(evidence core.Evidence, l *lowerer) *symbol.Symbol {
	switch e := evidence.(type) {
	case core.Given:
		for s := d.scope; s != nil; s = s.outer {
			if dict := s.given[e.Constraint]; dict != nil {
				return dict
			}
		}
		panic(fmt.Sprintf("nothing has the constraint %s %s", e.Trait.Name, e.Param.Name))
	case core.Number:
		return d.make(DictDef{Trait: symbol.Num, Type: e.Type}, nil)
	case core.NoValue:
		return d.make(DictDef{Trait: e.Trait, Type: symbol.Never}, nil)
	case *core.ByImpl:
		if known := d.seen[e]; known != nil {
			return known
		}
		for s := d.scope; s != nil; s = s.outer {
			if known := s.seen[e]; known != nil {
				return known
			}
		}
		def := DictDef{Trait: e.Impl.Trait, Impl: l.impls[e.Impl], Needs: make([]*symbol.Symbol, len(e.Needs))}
		var owner *dictScope
		for i, need := range e.Needs {
			def.Needs[i] = d.of(need, l)
			if s := d.owner[def.Needs[i]]; s != nil && (owner == nil || s.depth > owner.depth) {
				owner = s
			}
		}
		made, seen := d.make(def, owner), d.seen
		if owner != nil {
			seen = owner.seen
		}
		seen[e] = made
		return made
	}
	panic(fmt.Sprintf("unknown evidence %T", evidence))
}

// make returns the dictionary of a definition, which is made if there is none yet. owner is
// the function that it belongs to, or nil.
func (d *dicts) make(def DictDef, owner *dictScope) *symbol.Symbol {
	made, known := &d.made, d.known
	if owner != nil {
		made, known = &owner.made, owner.known
	}
	key := fmt.Sprint(d.id(def.Trait), d.id(def.Impl), d.id(def.Type))
	for _, need := range def.Needs {
		key += fmt.Sprint(" ", d.id(need))
	}
	if known[key] == nil {
		name := def.Trait.Name + "_"
		if def.Impl != nil {
			name += def.Impl.Decl.Target.String()
		} else {
			name += def.Type.Name
		}
		def.Sym = newDict(name)
		known[key] = def.Sym
		*made = append(*made, def)
		if owner != nil {
			d.owner[def.Sym] = owner
		}
	}
	return known[key]
}

// id returns a number for a pointer.
func (d *dicts) id(of any) int {
	if d.ids[of] == 0 {
		d.ids[of] = len(d.ids) + 1
	}
	return d.ids[of]
}

// place makes a dictionary in an expression that mentions it n times. That happens as late
// as possible, so that a path which does not need it does not make it, but outside of all
// functions, which can run many times.
func place(expr Expr, def DictDef, n int) Expr {
	// branch looks for the mentions in one of several expressions
	branch := func(branches ...*Expr) bool {
		for _, b := range branches {
			if found := uses(*b, def.Sym); found == n {
				*b = place(*b, def, n)
				return true
			} else if found > 0 {
				return false
			}
		}
		return false
	}
	// inside does the same for what is in a complex expression. It returns nil if the
	// dictionary has to be made before that
	inside := func(c CExpr) CExpr {
		switch c := c.(type) {
		case CIf:
			if branch(&c.Then, &c.Else) {
				return c
			}
		case CMatch:
			c.Arms = slices.Clone(c.Arms)
			branches := make([]*Expr, len(c.Arms))
			for i := range c.Arms {
				branches[i] = &c.Arms[i].Body
			}
			if branch(branches...) {
				return c
			}
		case CBlock:
			if branch(&c.Body) {
				return c
			}
		}
		return nil
	}
	switch e := expr.(type) {
	case EComplex:
		if c := inside(e.C); c != nil {
			return EComplex{C: c}
		}
	case ELet:
		switch uses(EComplex{C: e.Bind}, def.Sym) {
		case 0:
			e.Body = place(e.Body, def, n)
			return e
		case n:
			if c := inside(e.Bind); c != nil {
				e.Bind = c
				return e
			}
		}
	case EFuncs:
		if uses(e.Body, def.Sym) == n {
			e.Body = place(e.Body, def, n)
			return e
		}
	case ELetDict:
		if !slices.Contains(e.Needs, def.Sym) {
			e.Body = place(e.Body, def, n)
			return e
		}
	}
	return ELetDict{DictDef: def, Body: expr}
}
