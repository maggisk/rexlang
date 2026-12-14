package ir

import "github.com/maggisk/rexlang/internal/symbol"

// Shake removes everything that cannot run. What runs is main or the tests, what the
// program does when it starts (_ = ...), and what any of these use. Types always stay.
func Shake(prog *Program) *Program {
	var roots []*symbol.Symbol
	root := func(s *symbol.Symbol) { roots = append(roots, s) }
	if prog.Start != nil {
		refsTo(root).callee(*prog.Start)
	}
	for _, d := range prog.Decls {
		switch d := d.(type) {
		case DConst:
			if d.Sym.Name == "_" {
				Refs(d.Body, root)
			}
		case DTest:
			Refs(d.Body, root)
		}
	}
	return keep(prog, roots, true)
}

// ShakeFrom removes what the given definitions do not use.
func ShakeFrom(prog *Program, roots []*symbol.Symbol) *Program { return keep(prog, roots, false) }

// keep returns the program with what can be reached from a list of symbols. unnamed says
// whether tests and _ = ... stay.
func keep(prog *Program, queue []*symbol.Symbol, unnamed bool) *Program {
	uses := map[*symbol.Symbol]func(refs){}
	for _, d := range prog.Decls {
		switch d := d.(type) {
		case DConst:
			uses[d.Sym] = func(r refs) { r.expr(d.Body) }
		case DFuncs:
			// They jump to each other, so all or none are used. The first one has what all use
			first := d.Funcs[0].Sym
			uses[first] = func(r refs) { r.group(&d.FuncGroup) }
			for _, f := range d.Funcs[1:] {
				uses[f.Sym] = func(r refs) { r.name(first) }
			}
		case DDict:
			uses[d.Sym] = func(r refs) { r.dict(d.DictDef) }
		}
	}
	reachable := map[*symbol.Symbol]bool{}
	for len(queue) > 0 {
		s := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		if !reachable[s] {
			reachable[s] = true
			if mentions := uses[s]; mentions != nil {
				mentions(refsTo(func(s *symbol.Symbol) { queue = append(queue, s) }))
			}
		}
	}

	kept := &Program{Start: prog.Start, Tests: prog.Tests, Marked: prog.Marked, Tree: prog.Tree}
	made, traits := map[*Impl]bool{}, map[*symbol.Symbol]bool{}
	for _, d := range prog.Decls {
		used := true
		switch d := d.(type) {
		case DExternal:
			used = reachable[d.Sym]
		case DFuncs:
			used = reachable[d.Funcs[0].Sym]
		case DDict:
			used = reachable[d.Sym]
		case DConst:
			used = reachable[d.Sym] || unnamed && d.Sym.Name == "_"
		case DTest:
			used = unnamed
		}
		if !used {
			continue
		}
		kept.Decls = append(kept.Decls, d)
		dictionaries(d, func(def DictDef) {
			made[def.Impl], traits[def.Trait] = true, true
		}, func(p DictParam) { traits[p.Trait] = true })
	}
	// A method of a dictionary can take dictionaries of other traits
	for more := true; more; {
		more = false
		for _, d := range kept.Decls {
			if t, ok := d.(DTrait); ok && traits[t.Sym] {
				for _, m := range t.Methods {
					for _, c := range m.Scheme.Constraints {
						more = more || !traits[c.Trait]
						traits[c.Trait] = true
					}
				}
			}
		}
	}
	decls := kept.Decls
	kept.Decls = nil
	for _, d := range decls {
		switch d := d.(type) {
		case DTrait:
			if !traits[d.Sym] {
				continue
			}
		case DImpl:
			if !made[d.Impl] {
				continue
			}
		}
		kept.Decls = append(kept.Decls, d)
	}
	return kept
}

// dictionaries calls def for every dictionary that a declaration makes, and param for every
// one that a function in it gets.
func dictionaries(d Decl, def func(DictDef), param func(DictParam)) {
	switch d := d.(type) {
	case DDict:
		def(d.DictDef)
	case DFuncs:
		d.dictionaries(def, param)
	case DConst:
		exprDictionaries(d.Body, def, param)
	case DTest:
		exprDictionaries(d.Body, def, param)
	}
}

func (g *FuncGroup) dictionaries(def func(DictDef), param func(DictParam)) {
	for _, f := range g.Funcs {
		for _, p := range f.Dicts {
			param(p)
		}
		for _, d := range f.Entry {
			def(d)
		}
		exprDictionaries(f.Body, def, param)
	}
}

func exprDictionaries(expr Expr, def func(DictDef), param func(DictParam)) {
	walk(expr, func(e Expr) {
		switch e := e.(type) {
		case ELetDict:
			def(e.DictDef)
		case EFuncs:
			for _, g := range e.Groups {
				for _, f := range g.Funcs {
					for _, p := range f.Dicts {
						param(p)
					}
					for _, d := range f.Entry {
						def(d)
					}
				}
			}
		}
	})
}

// walk calls visit for an expression and all expressions in it, also those in functions.
func walk(expr Expr, visit func(Expr)) {
	visit(expr)
	inside := func(c CExpr) {
		switch c := c.(type) {
		case CIf:
			walk(c.Then, visit)
			walk(c.Else, visit)
		case CMatch:
			for _, arm := range c.Arms {
				walk(arm.Body, visit)
			}
		case CLambda:
			walk(c.Body, visit)
		case CBlock:
			walk(c.Body, visit)
		}
	}
	switch e := expr.(type) {
	case EComplex:
		inside(e.C)
	case ELet:
		inside(e.Bind)
		walk(e.Body, visit)
	case EFuncs:
		for _, g := range e.Groups {
			for _, f := range g.Funcs {
				walk(f.Body, visit)
			}
		}
		walk(e.Body, visit)
	case ELetDict:
		walk(e.Body, visit)
	}
}
