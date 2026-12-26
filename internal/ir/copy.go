package ir

import (
	"fmt"

	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// copier copies code with other types in it, and if names is not nil, with names and type
// parameters of its own for everything that the code defines.
type copier struct {
	types map[*types.Param]types.Type
	names map[*symbol.Symbol]*symbol.Symbol
	jumps map[*symbol.Symbol]*symbol.Symbol // where a jump goes to instead. It can be nil
	waits *waiter                           // puts in what it has found out. It can be nil
}

// withTypes returns an expression with types instead of some type parameters.
func withTypes(expr Expr, params []*types.Param, args []types.Type) Expr {
	c := copier{types: map[*types.Param]types.Type{}}
	for i, p := range params {
		c.types[p] = args[i]
	}
	return c.expr(expr)
}

// copyOf returns a function that does the same as another one. What it defines has symbols of
// its own, for which CopyOf says where they are from. Where the function mentions itself, the
// copy does not mention the copy, but the function.
func copyOf(f *Func) *Func {
	c := copier{types: map[*types.Param]types.Type{}, names: map[*symbol.Symbol]*symbol.Symbol{}}
	copied := c.function(f)
	copied.Sym = symbol.Copy(f.Sym)
	return copied
}

// copyOfGroup does the same for functions at top level. Where they jump to each other, the copies do
// that too.
func copyOfGroup(g *FuncGroup) *FuncGroup {
	jumps := map[*symbol.Symbol]*symbol.Symbol{}
	for _, f := range g.Funcs {
		jumps[f.Sym] = symbol.Copy(f.Sym)
	}
	return &FuncGroup{Loop: g.Loop, Joined: g.Joined, Funcs: each(g.Funcs, func(f *Func) *Func {
		c := copier{types: map[*types.Param]types.Type{}, names: map[*symbol.Symbol]*symbol.Symbol{}, jumps: jumps}
		copied := c.function(f)
		copied.Sym = jumps[f.Sym]
		return copied
	})}
}

// defines returns the symbol for something that the code defines.
func (c copier) defines(s *symbol.Symbol) *symbol.Symbol {
	if c.names != nil {
		c.names[s] = symbol.Copy(s)
	}
	return c.symbol(s)
}

// symbol returns what stands for something that is mentioned.
func (c copier) symbol(s *symbol.Symbol) *symbol.Symbol {
	if own := c.names[s]; own != nil {
		return own
	}
	return s
}

func (c copier) symbols(list []*symbol.Symbol) []*symbol.Symbol { return each(list, c.symbol) }

func (c copier) ty(ty types.Type) types.Type {
	if ty == nil {
		return nil
	}
	if c.waits != nil {
		return c.waits.found(ty)
	}
	return types.Map(ty, func(leaf types.Type) types.Type {
		if p, ok := leaf.(*types.Param); ok && c.types[p] != nil {
			return c.types[p]
		}
		return leaf
	})
}

// scheme copies the type of a definition, and has to see it before everything in there.
func (c copier) scheme(s types.Scheme) types.Scheme {
	if c.names != nil {
		for _, p := range s.Params {
			c.types[p] = &types.Param{Name: p.Name}
		}
	}
	return types.Scheme{Params: each(s.Params, c.param), Constraints: each(s.Constraints, c.constraint), Ty: c.ty(s.Ty)}
}

// param returns the type parameter that stands for one of a definition in the code.
func (c copier) param(p *types.Param) *types.Param { return c.ty(p).(*types.Param) }

func (c copier) constraint(of types.Constraint) types.Constraint {
	return types.Constraint{Trait: of.Trait, Param: c.param(of.Param)}
}

func (c copier) function(f *Func) *Func {
	if f.Impl != nil && c.names != nil {
		panic("an impl has only one function for each method")
	}
	copied := &Func{Sym: f.Sym, Scheme: c.scheme(f.Scheme), Impl: f.Impl, Method: f.Method}
	for _, d := range f.Dicts {
		copied.Dicts = append(copied.Dicts, DictParam{Sym: c.defines(d.Sym), Constraint: c.constraint(d.Constraint), Fixed: d.Fixed})
	}
	copied.Params = c.params(f.Params)
	copied.Entry = each(f.Entry, c.dict)
	copied.Body = c.expr(f.Body)
	if c.waits != nil {
		copied.Waits = c.waits.isTrue(c.waits.funcs[f.Sym].waits)
	}
	return copied
}

func (c copier) params(params []Param) []Param {
	return each(params, func(p Param) Param { return Param{Sym: c.defines(p.Sym), Ty: c.ty(p.Ty), Fixed: p.Fixed} })
}

func (c copier) dict(d DictDef) DictDef {
	d.Needs = c.symbols(d.Needs)
	d.Sym = c.defines(d.Sym)
	return d
}

func (c copier) expr(expr Expr) Expr {
	switch e := expr.(type) {
	case EAtom:
		return EAtom{A: c.atom(e.A)}
	case EComplex:
		return EComplex{C: c.cexpr(e.C)}
	case ELet:
		scheme := c.scheme(e.Scheme)
		bind := c.cexpr(e.Bind)
		return ELet{Sym: c.defines(e.Sym), Scheme: scheme, Bind: bind, Body: c.expr(e.Body)}
	case EFuncs:
		for _, g := range e.Groups { // they can all mention each other
			for _, f := range g.Funcs {
				c.defines(f.Sym)
			}
		}
		groups := each(e.Groups, func(g *FuncGroup) *FuncGroup {
			return &FuncGroup{Loop: g.Loop, Joined: g.Joined, Funcs: each(g.Funcs, func(f *Func) *Func {
				copied := c.function(f)
				copied.Sym = c.symbol(f.Sym)
				return copied
			})}
		})
		return EFuncs{Groups: groups, Body: c.expr(e.Body)}
	case ELetDict:
		def := c.dict(e.DictDef)
		return ELetDict{DictDef: def, Body: c.expr(e.Body)}
	case EJump:
		jump := EJump{Callee: c.callee(e.Callee), Args: c.atoms(e.Args), Ty: c.ty(e.Ty)}
		if to := c.jumps[e.Sym]; to != nil {
			jump.Sym = to
		}
		return jump
	}
	panic(fmt.Sprintf("unknown expression %T", expr))
}

func (c copier) callee(of Callee) Callee {
	if c.waits != nil {
		return c.waits.foundCallee(of)
	}
	of.Sym = c.symbol(of.Sym)
	if of.Of != nil {
		of.Of = c.symbol(of.Of)
	}
	of.Types = each(of.Types, c.ty)
	of.Dicts = c.symbols(of.Dicts)
	return of
}

func (c copier) atoms(atoms []Atom) []Atom { return each(atoms, c.atom) }

func (c copier) atom(a Atom) Atom {
	switch a := a.(type) {
	case AVar:
		return AVar{Sym: c.symbol(a.Sym), Ty: c.ty(a.Ty), Types: each(a.Types, c.ty)}
	case AFunc:
		return AFunc{Callee: c.callee(a.Callee), Ty: c.ty(a.Ty)}
	}
	return a
}

func (c copier) cexpr(expr CExpr) CExpr {
	switch e := expr.(type) {
	case CAtom:
		return CAtom{A: c.atom(e.A)}
	case CCall:
		return CCall{Callee: c.callee(e.Callee), Args: c.atoms(e.Args), Ty: c.ty(e.Ty)}
	case CPartial:
		return CPartial{Callee: c.callee(e.Callee), Args: c.atoms(e.Args), Ty: c.ty(e.Ty)}
	case CApp:
		return CApp{Func: c.atom(e.Func), Arg: c.atom(e.Arg), Ty: c.ty(e.Ty)}
	case CBinop:
		return CBinop{Op: e.Op, Left: c.atom(e.Left), Right: c.atom(e.Right), Ty: c.ty(e.Ty), Num: c.number(e.Num), At: e.At}
	case CUnaryMinus:
		return CUnaryMinus{Expr: c.atom(e.Expr), Ty: c.ty(e.Ty), Num: c.number(e.Num)}
	case CIf:
		return CIf{Cond: c.atom(e.Cond), Then: c.expr(e.Then), Else: c.expr(e.Else), Ty: c.ty(e.Ty)}
	case CMatch:
		scrutinee := c.atom(e.Scrutinee)
		arms := each(e.Arms, func(arm MatchArm) MatchArm {
			pat := c.pattern(arm.Pat)
			return MatchArm{Pat: pat, Body: c.expr(arm.Body)}
		})
		return CMatch{Scrutinee: scrutinee, Arms: arms, Ty: c.ty(e.Ty)}
	case CLambda:
		params := c.params(e.Params)
		return CLambda{Params: params, Body: c.expr(e.Body), Ty: c.ty(e.Ty)}
	case CRecord:
		return CRecord{Type: e.Type, Ty: c.ty(e.Ty), Fields: each(e.Fields, func(f FieldInit) FieldInit {
			return FieldInit{Name: f.Name, Value: c.atom(f.Value)}
		})}
	case CFieldAccess:
		return CFieldAccess{Record: c.atom(e.Record), Field: e.Field, Type: e.Type, Ty: c.ty(e.Ty)}
	case CRecordUpdate:
		return CRecordUpdate{Record: c.atom(e.Record), Ty: c.ty(e.Ty), Updates: each(e.Updates, func(u FieldUpdate) FieldUpdate {
			return FieldUpdate{Path: u.Path, Types: u.Types, Value: c.atom(u.Value)}
		})}
	case CList:
		return CList{Items: c.atoms(e.Items), Ty: c.ty(e.Ty)}
	case CTuple:
		return CTuple{Items: c.atoms(e.Items), Ty: c.ty(e.Ty)}
	case CStringInterp:
		return CStringInterp{Parts: c.atoms(e.Parts)}
	case CBlock:
		return CBlock{Body: c.expr(e.Body)}
	case CAssert:
		return CAssert{Expr: c.atom(e.Expr), At: e.At, Values: c.atoms(e.Values), AreTexts: e.AreTexts}
	case CPosition:
		return CPosition{Value: c.atom(e.Value)}
	case CSameCtor:
		return CSameCtor{Left: c.atom(e.Left), Right: c.atom(e.Right)}
	}
	panic(fmt.Sprintf("unknown expression %T", expr))
}

// number copies the dictionary for arithmetic, which can be nil.
func (c copier) number(dict *symbol.Symbol) *symbol.Symbol {
	if dict == nil {
		return nil
	}
	return c.symbol(dict)
}

func (c copier) pattern(pat Pattern) Pattern {
	switch p := pat.(type) {
	case PVar:
		return PVar{Sym: c.defines(p.Sym), Ty: c.ty(p.Ty)}
	case PNil:
		return PNil{Ty: c.ty(p.Ty)}
	case PCons:
		return PCons{Head: c.pattern(p.Head), Tail: c.pattern(p.Tail), Ty: c.ty(p.Ty)}
	case PTuple:
		return PTuple{Pats: each(p.Pats, c.pattern), Ty: c.ty(p.Ty)}
	case PCtor:
		return PCtor{Sym: p.Sym, Args: each(p.Args, c.pattern), Ty: c.ty(p.Ty)}
	case PRecord:
		return PRecord{Type: p.Type, Ty: c.ty(p.Ty), Fields: each(p.Fields, func(f PRecordField) PRecordField {
			return PRecordField{Name: f.Name, Pat: c.pattern(f.Pat)}
		})}
	case POr:
		return POr{Alts: each(p.Alts, c.pattern)}
	}
	return pat
}

// each returns what a function makes of each element, in their order.
func each[A, B any](list []A, of func(A) B) []B {
	if list == nil {
		return nil
	}
	out := make([]B, len(list))
	for i, a := range list {
		out[i] = of(a)
	}
	return out
}
