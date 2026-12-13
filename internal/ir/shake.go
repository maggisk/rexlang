package ir

import "github.com/maggisk/rexlang/internal/symbol"

// Shake removes the definitions that cannot run. What runs is main or the tests,
// what the program does when it starts (_ = ...), the impls, which values can
// find, and what any of these use. Types always stay.
func Shake(prog *Program) *Program {
	uses := map[*symbol.Symbol][]*symbol.Symbol{}
	var queue []*symbol.Symbol
	if prog.Main != nil {
		queue = append(queue, prog.Main)
	}
	for _, d := range prog.Decls {
		switch d := d.(type) {
		case DLet:
			if d.Sym.Name == "_" {
				queue = append(queue, Refs(d.Body)...)
			} else {
				uses[d.Sym] = Refs(d.Body)
			}
		case DLetRec:
			for _, b := range d.Bindings {
				uses[b.Sym] = Refs(EComplex{C: b.Bind})
			}
		case DImpl:
			for _, m := range d.Methods {
				queue = append(queue, Refs(m.Body)...)
			}
		case DTest:
			queue = append(queue, Refs(d.Body)...)
		}
	}
	return keep(prog, uses, queue)
}

// ShakeFrom removes what the given definitions do not use.
func ShakeFrom(prog *Program, roots []*symbol.Symbol) *Program {
	uses := map[*symbol.Symbol][]*symbol.Symbol{}
	Definitions(prog, func(s *symbol.Symbol, body Expr) { uses[s] = Refs(body) })
	return keep(prog, uses, roots)
}

// keep returns the program with what can be reached from a list of symbols.
func keep(prog *Program, uses map[*symbol.Symbol][]*symbol.Symbol, queue []*symbol.Symbol) *Program {
	reachable := map[*symbol.Symbol]bool{}
	for len(queue) > 0 {
		s := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		if !reachable[s] {
			reachable[s] = true
			queue = append(queue, uses[s]...)
		}
	}
	kept := &Program{Main: prog.Main, Start: prog.Start, Tree: prog.Tree, Missing: prog.Missing}
	for _, d := range prog.Decls {
		used := true
		switch d := d.(type) {
		case DLet:
			used = d.Sym.Name == "_" || reachable[d.Sym]
		case DLetRec:
			used = false
			for _, b := range d.Bindings {
				used = used || reachable[b.Sym]
			}
		case DExternal:
			used = reachable[d.Sym]
		}
		if used {
			kept.Decls = append(kept.Decls, d)
		}
	}
	return kept
}

// Definitions calls visit for every definition that has a name.
func Definitions(prog *Program, visit func(s *symbol.Symbol, body Expr)) {
	for _, d := range prog.Decls {
		switch d := d.(type) {
		case DLet:
			if d.Sym.Name != "_" {
				visit(d.Sym, d.Body)
			}
		case DLetRec:
			for _, b := range d.Bindings {
				visit(b.Sym, EComplex{C: b.Bind})
			}
		}
	}
}

// Refs returns the symbols that an expression refers to, in the order in which
// they occur. Local variables are among them.
func Refs(expr Expr) []*symbol.Symbol {
	var refs []*symbol.Symbol
	exprRefs(expr, &refs)
	return refs
}

func exprRefs(expr Expr, refs *[]*symbol.Symbol) {
	switch e := expr.(type) {
	case EAtom:
		atomRefs(refs, e.A)
	case EComplex:
		cexprRefs(e.C, refs)
	case ELet:
		cexprRefs(e.Bind, refs)
		exprRefs(e.Body, refs)
	case ELetRec:
		for _, b := range e.Bindings {
			cexprRefs(b.Bind, refs)
		}
		exprRefs(e.Body, refs)
	}
}

func cexprRefs(c CExpr, refs *[]*symbol.Symbol) {
	switch e := c.(type) {
	case CAtom:
		atomRefs(refs, e.A)
	case CApp:
		atomRefs(refs, e.Func, e.Arg)
	case CBinop:
		atomRefs(refs, e.Left, e.Right)
	case CUnaryMinus:
		atomRefs(refs, e.Expr)
	case CIf:
		atomRefs(refs, e.Cond)
		exprRefs(e.Then, refs)
		exprRefs(e.Else, refs)
	case CMatch:
		atomRefs(refs, e.Scrutinee)
		for _, arm := range e.Arms {
			exprRefs(arm.Body, refs)
		}
	case CLambda:
		exprRefs(e.Body, refs)
	case CRecord:
		for _, f := range e.Fields {
			atomRefs(refs, f.Value)
		}
	case CFieldAccess:
		atomRefs(refs, e.Record)
	case CRecordUpdate:
		atomRefs(refs, e.Record)
		for _, u := range e.Updates {
			atomRefs(refs, u.Value)
		}
	case CList:
		atomRefs(refs, e.Items...)
	case CTuple:
		atomRefs(refs, e.Items...)
	case CStringInterp:
		atomRefs(refs, e.Parts...)
	case CAssert:
		atomRefs(refs, e.Expr)
	case CBlock:
		exprRefs(e.Body, refs)
	}
}

// Unsupported returns an error if the program needs something that the backends
// cannot do yet.
func (p *Program) Unsupported() error {
	if err := p.Missing[nil]; err != nil {
		return err
	}
	var found error
	Definitions(p, func(s *symbol.Symbol, _ Expr) {
		if err := p.Missing[s]; err != nil && found == nil {
			found = err
		}
	})
	return found
}

func atomRefs(refs *[]*symbol.Symbol, atoms ...Atom) {
	for _, a := range atoms {
		if v, ok := a.(AVar); ok {
			*refs = append(*refs, v.Sym)
		}
	}
}
