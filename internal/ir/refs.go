package ir

import (
	"slices"

	"github.com/maggisk/rexlang/internal/symbol"
)

// Refs calls visit for everything with a name that an expression mentions, in the order in
// which it stands there: functions, values and dictionaries, also local ones. Making a
// dictionary mentions all functions of the impl.
func Refs(expr Expr, visit func(*symbol.Symbol)) { refsTo(visit).expr(expr) }

// Mentions calls visit for everything with a name that some expression of a program mentions.
func Mentions(prog *Program, visit func(*symbol.Symbol)) {
	r := refsTo(visit)
	for _, d := range prog.Decls {
		switch d := d.(type) {
		case DFuncs:
			r.group(&d.FuncGroup)
		case DDict:
			r.dict(d.DictDef)
		case DConst:
			r.expr(d.Body)
		case DTest:
			r.expr(d.Body)
		}
	}
}

// refs is what to do with the things that a program mentions.
type refs struct {
	name func(*symbol.Symbol) // functions, values and dictionaries
	made func(DictDef)        // a dictionary is made
	call func(*symbol.Symbol) // a method is called that a dictionary has
	jump func(*symbol.Symbol) // a function that the program goes on with
}

func refsTo(visit func(*symbol.Symbol)) refs {
	r := refs{name: visit, call: func(*symbol.Symbol) {}, jump: visit}
	r.made = func(d DictDef) {
		if d.Impl != nil {
			for _, m := range d.Impl.Methods {
				visit(m)
			}
		}
	}
	return r
}

func (r refs) expr(expr Expr) {
	switch e := expr.(type) {
	case EAtom:
		r.atoms(e.A)
	case EComplex:
		r.cexpr(e.C)
	case ELet:
		r.cexpr(e.Bind)
		r.expr(e.Body)
	case EFuncs:
		for _, g := range e.Groups {
			r.group(g)
		}
		r.expr(e.Body)
	case ELetDict:
		r.dict(e.DictDef)
		r.expr(e.Body)
	case EJump:
		r.atoms(e.Args...)
		r.jump(e.Sym)
		for _, d := range e.Dicts {
			r.name(d)
		}
	}
}

// Uses calls visit for everything that the functions mention, as Refs does, but not for where they
// only jump to.
func (g *FuncGroup) Uses(visit func(*symbol.Symbol)) {
	r := refsTo(visit)
	r.jump = func(*symbol.Symbol) {}
	r.group(g)
}

func (r refs) group(g *FuncGroup) {
	for _, f := range g.Funcs {
		for _, d := range f.Entry {
			r.dict(d)
		}
		r.expr(f.Body)
	}
}

func (r refs) dict(d DictDef) {
	r.made(d)
	for _, need := range d.Needs {
		r.name(need)
	}
}

func (r refs) callee(c Callee) {
	if c.Of != nil {
		r.name(c.Of)
		r.call(c.Sym)
	} else {
		r.name(c.Sym)
	}
	for _, d := range c.Dicts {
		r.name(d)
	}
}

func (r refs) atoms(atoms ...Atom) {
	for _, a := range atoms {
		switch a := a.(type) {
		case AVar:
			r.name(a.Sym)
		case AFunc:
			r.callee(a.Callee)
		}
	}
}

func (r refs) cexpr(c CExpr) {
	switch e := c.(type) {
	case CAtom:
		r.atoms(e.A)
	case CCall:
		r.atoms(e.Args...)
		r.callee(e.Callee)
	case CPartial:
		r.atoms(e.Args...)
		r.callee(e.Callee)
	case CApp:
		r.atoms(e.Func, e.Arg)
	case CBinop:
		r.atoms(e.Left, e.Right)
		if e.Num != nil {
			r.name(e.Num)
		}
	case CUnaryMinus:
		r.atoms(e.Expr)
		if e.Num != nil {
			r.name(e.Num)
		}
	case CIf:
		r.atoms(e.Cond)
		r.expr(e.Then)
		r.expr(e.Else)
	case CMatch:
		r.atoms(e.Scrutinee)
		for _, arm := range e.Arms {
			r.expr(arm.Body)
		}
	case CLambda:
		r.expr(e.Body)
	case CRecord:
		for _, f := range e.Fields {
			r.atoms(f.Value)
		}
	case CFieldAccess:
		r.atoms(e.Record)
	case CRecordUpdate:
		r.atoms(e.Record)
		for _, u := range e.Updates {
			r.atoms(u.Value)
		}
	case CList:
		r.atoms(e.Items...)
	case CTuple:
		r.atoms(e.Items...)
	case CStringInterp:
		r.atoms(e.Parts...)
	case CAssert:
		r.atoms(e.Expr)
		r.atoms(e.Values...)
	case CPosition:
		r.atoms(e.Value)
	case CSameCtor:
		r.atoms(e.Left, e.Right)
	case CBlock:
		r.expr(e.Body)
	}
}

// uses counts how often an expression mentions something.
func uses(expr Expr, of *symbol.Symbol) int {
	n := 0
	Refs(expr, func(s *symbol.Symbol) {
		if s == of {
			n++
		}
	})
	return n
}

// Way returns the shortest way from what an expression mentions to something that is wanted, or nil if there is none. Each
// symbol is mentioned by the definition of the one before it. start is what Refs of the expression does.
func Way(prog *Program, start func(visit func(*symbol.Symbol)), wanted func(*symbol.Symbol) bool) []*symbol.Symbol {
	uses := map[*symbol.Symbol]func(func(*symbol.Symbol)){}
	for _, d := range prog.Decls {
		switch d := d.(type) {
		case DConst:
			uses[d.Sym] = func(visit func(*symbol.Symbol)) { Refs(d.Body, visit) }
		case DFuncs:
			for _, f := range d.Funcs {
				uses[f.Sym] = func(visit func(*symbol.Symbol)) { refsTo(visit).group(&FuncGroup{Funcs: []*Func{f}}) }
			}
		case DDict:
			uses[d.Sym] = func(visit func(*symbol.Symbol)) { refsTo(visit).dict(d.DictDef) }
		}
	}
	from := map[*symbol.Symbol]*symbol.Symbol{}
	var queue, way []*symbol.Symbol
	reach := func(before *symbol.Symbol) func(*symbol.Symbol) {
		return func(s *symbol.Symbol) {
			if _, known := from[s]; !known {
				from[s] = before
				queue = append(queue, s)
			}
		}
	}
	start(reach(nil))
	for i := 0; i < len(queue); i++ {
		s := queue[i]
		if wanted(s) {
			for ; s != nil; s = from[s] {
				way = append(way, s)
			}
			slices.Reverse(way)
			return way
		}
		if uses[s] != nil {
			uses[s](reach(s))
		}
	}
	return nil
}

// StartRefs calls visit for what the program starts with and the dictionaries that it gets.
func (p *Program) StartRefs(visit func(*symbol.Symbol)) { refsTo(visit).callee(*p.Start) }

// Definitions calls visit for every definition of the program that has a name. refs does
// what Refs does for its value.
func Definitions(prog *Program, visit func(s *symbol.Symbol, refs func(func(*symbol.Symbol)))) {
	for _, d := range prog.Decls {
		switch d := d.(type) {
		case DConst:
			if d.Sym.Name != "_" {
				visit(d.Sym, func(visit func(*symbol.Symbol)) { Refs(d.Body, visit) })
			}
		case DFuncs:
			for _, f := range d.Funcs {
				if f.Impl == nil {
					visit(f.Sym, func(visit func(*symbol.Symbol)) { refsTo(visit).group(&FuncGroup{Funcs: []*Func{f}}) })
				}
			}
		}
	}
}
