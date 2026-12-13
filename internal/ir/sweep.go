package ir

import (
	"slices"

	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/symbol"
)

// sweep removes local functions and values that nothing uses. A value that nothing uses is
// worked out nevertheless, under the name _, if that can do something.
func sweep(expr Expr) Expr {
	return sweeper{}.expr(expr)
}

// sweeper has the local names that are used in what comes after a place. It goes through
// the code backwards.
type sweeper map[*symbol.Symbol]bool

func (s sweeper) refs() refs { return refsTo(func(used *symbol.Symbol) { s[used] = true }) }

func (s sweeper) atoms(atoms ...Atom) {
	s.refs().atoms(atoms...)
}

func (s sweeper) expr(expr Expr) Expr {
	switch e := expr.(type) {
	case EComplex:
		return EComplex{C: s.cexpr(e.C)}
	case ELet:
		e.Body = s.expr(e.Body)
		if !s[e.Sym] {
			if doesNothing(e.Bind) {
				return e.Body
			}
			if e.Sym.Name != "_" {
				e.Sym = symbol.NewLocal("_", diag.Span{})
			}
		}
		e.Bind = s.cexpr(e.Bind)
		return e
	case EFuncs:
		e.Body = s.expr(e.Body)
		done := map[*FuncGroup]bool{}
		for more := true; more; { // a function that is used can use others
			more = false
			for _, g := range e.Groups {
				if !done[g] && slices.ContainsFunc(g.Funcs, func(f *Func) bool { return s[f.Sym] }) {
					done[g], more = true, true
					for _, f := range g.Funcs {
						for _, d := range f.Entry {
							s.refs().dict(d)
						}
						f.Body = s.expr(f.Body)
					}
				}
			}
		}
		e.Groups = slices.DeleteFunc(e.Groups, func(g *FuncGroup) bool { return !done[g] })
		if len(e.Groups) == 0 {
			return e.Body
		}
		return e
	case ELetDict:
		e.Body = s.expr(e.Body)
		if !s[e.Sym] {
			return e.Body
		}
		s.refs().dict(e.DictDef)
		return e
	}
	s.refs().expr(expr)
	return expr
}

func (s sweeper) cexpr(c CExpr) CExpr {
	switch e := c.(type) {
	case CIf:
		e.Then, e.Else = s.expr(e.Then), s.expr(e.Else)
		s.atoms(e.Cond)
		return e
	case CMatch:
		e.Arms = slices.Clone(e.Arms)
		for i, arm := range e.Arms {
			e.Arms[i].Body = s.expr(arm.Body)
		}
		s.atoms(e.Scrutinee)
		return e
	case CLambda:
		e.Body = s.expr(e.Body)
		return e
	case CBlock:
		e.Body = s.expr(e.Body)
		return e
	}
	s.refs().cexpr(c)
	return c
}
