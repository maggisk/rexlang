package ir

import (
	"fmt"
	"slices"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/modules"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// Lower turns a typed program into IR. Every definition and impl comes after the
// definitions that it mentions, see core.Module. With tests, the result has the tests of the entry module. Otherwise it
// starts with its main, if the type checker was asked for that.
func Lower(p *core.Program, tests bool) *Program {
	entry := p.Entries[0]
	l := &lowerer{entry: entry.Source, tree: p, prog: &Program{Tree: p, Missing: map[*symbol.Symbol]error{}}}
	for _, m := range p.Modules {
		if !m.Source.ForTests || tests {
			l.module(m)
		}
	}
	if tests {
		l.source, l.current = entry.Source, nil
		for _, t := range entry.Tests {
			l.add(DTest{Name: t.Name, Body: l.body(t.Body)})
		}
	} else if start := p.Start; start != nil {
		l.prog.Main = start.Sym
		l.prog.Start = AVar{Sym: start.Sym, Ty: start.Ty, Types: start.Types, Evidence: start.Evidence}
	}
	return l.prog
}

// lowerer holds the state of lowering a program.
type lowerer struct {
	tree    *core.Program
	prog    *Program
	entry   *modules.Module
	source  *modules.Module // of the module that is being lowered
	current *symbol.Symbol  // the definition at top level, or nil for what always runs
	// How often what was not left out mentions each local variable
	mentions map[*symbol.Symbol]int
}

func (l *lowerer) add(d Decl) { l.prog.Decls = append(l.prog.Decls, d) }

// at says where a line of the module is. Only the file that the program starts
// with goes without its name.
func (l *lowerer) at(line int) string {
	file, n := l.source.Locate(line)
	if file == l.entry.Files[0] {
		return fmt.Sprintf("line %d", n)
	}
	return fmt.Sprintf("line %d of %s", n, file.Name)
}

// fresh returns a new variable that the source does not have.
func (l *lowerer) fresh(name string) *symbol.Symbol { return symbol.NewLocal("_"+name, diag.Span{}) }

// Types returns the types of a module that exist in the generated code.
func Types(m *core.Module) []DType {
	// Companion files can also use these types
	public := m.Source.Companion != nil || m.ID.IsStd(symbol.PreludePath) || m.ID.IsStd("Maybe") || m.ID.IsStd("Result")
	var types []DType
	for _, t := range m.Types {
		if t.External {
			continue
		}
		d := DType{Sym: t.Sym, Public: public, Decl: t}
		if t.Record {
			d.Record, d.Fields = t.Ctors[0].Sym, t.Ctors[0].Fields
		} else {
			for _, c := range t.Ctors {
				d.Ctors = append(d.Ctors, CtorDef{Sym: c.Sym, Args: len(c.Args)})
			}
		}
		types = append(types, d)
	}
	return types
}

func (l *lowerer) module(m *core.Module) {
	l.source = m.Source
	for _, t := range Types(m) {
		l.add(t)
	}
	for _, e := range m.Externals {
		l.add(DExternal{Sym: e.Sym, Scheme: e.Scheme})
	}
	for _, step := range m.Steps {
		switch {
		case step.Impl != nil:
			l.current = nil
			d := DImpl{Trait: step.Impl.Trait, Target: step.Impl.Target, Impl: step.Impl}
			for _, b := range step.Impl.Methods {
				d.Methods = append(d.Methods, ImplMethodDef{Sym: b.Sym, Scheme: b.Scheme, PerUse: b.PerUse, Body: l.body(b.Body)})
			}
			l.add(d)
		case step.Group.Recursive && len(step.Group.Bindings) > 1:
			var d DLetRec
			for _, b := range step.Group.Bindings {
				l.current = b.Sym
				d.Bindings = append(d.Bindings, RecBinding{Sym: b.Sym, Scheme: b.Scheme, Bind: function(l.body(b.Body))})
			}
			l.add(d)
		default:
			b := step.Group.Bindings[0]
			l.current = b.Sym
			if b.Sym.Name == "_" { // it runs, although nothing mentions it
				l.current = nil
			}
			l.add(DLet{Sym: b.Sym, Scheme: b.Scheme, PerUse: b.PerUse, Body: l.body(b.Body)})
		}
	}
}

// body lowers the body of a definition at top level, of a method or of a test.
func (l *lowerer) body(e core.Expr) Expr {
	l.mentions = map[*symbol.Symbol]int{}
	l.count(e, 1)
	return l.expr(e)
}

// count adds how often an expression mentions each local variable, or takes that
// away.
func (l *lowerer) count(e core.Expr, by int) {
	core.Walk(e, func(e core.Expr) bool {
		if v, ok := e.(*core.Var); ok && v.Sym.Kind == symbol.Local {
			l.mentions[v.Sym] += by
		}
		return true
	})
}

// function returns the value of a definition that uses itself, which is a lambda.
func function(body Expr) CExpr { return body.(EComplex).C.(CLambda) }

// ---------------------------------------------------------------------------
// Expressions
// ---------------------------------------------------------------------------

// expr converts an expression to ANF: complex subexpressions are named via let
// bindings.
func (l *lowerer) expr(expr core.Expr) Expr {
	switch e := expr.(type) {
	case *core.Int:
		return EAtom{A: AInt{Value: e.Value}}
	case *core.Float:
		return EAtom{A: AFloat{Value: e.Value}}
	case *core.String:
		return EAtom{A: AString{Value: e.Value}}
	case *core.Bool:
		return EAtom{A: ABool{Value: e.Value}}
	case *core.Unit:
		return EAtom{A: AUnit{}}
	case *core.Var:
		return EAtom{A: l.variable(e)}

	case *core.Lambda:
		return EComplex{C: CLambda{Param: e.Param, Body: l.expr(e.Body), Ty: e.Ty}}
	case *core.App:
		if e.Pipe {
			return l.atom(e.Arg, func(arg Atom) Expr {
				return l.atom(e.Func, func(fn Atom) Expr { return EComplex{C: CApp{Func: fn, Arg: arg, Ty: e.Ty}} })
			})
		}
		return l.atom(e.Func, func(fn Atom) Expr {
			return l.atom(e.Arg, func(arg Atom) Expr {
				return EComplex{C: CApp{Func: fn, Arg: arg, Ty: e.Ty}}
			})
		})
	case *core.Let:
		return l.let(e)
	case *core.If:
		return l.atom(e.Cond, func(cond Atom) Expr {
			return EComplex{C: CIf{Cond: cond, Then: l.expr(e.Then), Else: l.expr(e.Else), Ty: e.Ty}}
		})
	case *core.Match:
		return l.atom(e.Scrutinee, func(scrutinee Atom) Expr {
			arms := make([]MatchArm, len(e.Arms))
			for i, arm := range e.Arms {
				arms[i] = MatchArm{Pat: lowerPattern(arm.Pat), Body: l.expr(arm.Body)}
			}
			return EComplex{C: CMatch{Scrutinee: scrutinee, Arms: arms, Ty: e.Ty}}
		})

	case *core.Binary:
		return l.atom(e.Left, func(left Atom) Expr {
			return l.atom(e.Right, func(right Atom) Expr {
				return EComplex{C: CBinop{Op: e.Op, Left: left, Right: right, Ty: e.Ty, Number: e.Number}}
			})
		})
	case *core.Negate:
		return l.atom(e.Expr, func(a Atom) Expr {
			return EComplex{C: CUnaryMinus{Expr: a, Ty: e.Ty, Number: e.Number}}
		})

	case *core.List:
		return l.atoms(e.Items, func(items []Atom) Expr { return EComplex{C: CList{Items: items, Ty: e.Ty}} })
	case *core.Tuple:
		return l.atoms(e.Items, func(items []Atom) Expr { return EComplex{C: CTuple{Items: items, Ty: e.Ty}} })
	case *core.Interp:
		return l.atoms(e.Parts, func(parts []Atom) Expr { return EComplex{C: CStringInterp{Parts: parts}} })
	case *core.Record:
		values := make([]core.Expr, len(e.Fields))
		for i, f := range e.Fields {
			values[i] = f.Value
		}
		return l.atoms(values, func(atoms []Atom) Expr {
			fields := make([]FieldInit, len(atoms))
			for i, f := range e.Fields {
				fields[i] = FieldInit{Name: f.Name, Value: atoms[i]}
			}
			return EComplex{C: CRecord{Type: recordOf(e.Ty), Fields: fields, Ty: e.Ty}}
		})
	case *core.Access:
		return l.atom(e.Record, func(record Atom) Expr {
			return EComplex{C: CFieldAccess{Record: record, Field: e.Field, Type: recordOf(e.Record.Type()), Ty: e.Ty}}
		})
	case *core.Update:
		return l.atom(e.Record, func(record Atom) Expr {
			values := make([]core.Expr, len(e.Changes))
			for i, c := range e.Changes {
				values[i] = c.Value
			}
			return l.atoms(values, func(atoms []Atom) Expr {
				updates := make([]FieldUpdate, len(atoms))
				for i, c := range e.Changes {
					updates[i].Value = atoms[i]
					for _, part := range c.Path {
						updates[i].Path = append(updates[i].Path, part.Field)
						updates[i].Types = append(updates[i].Types, recordOf(part.Record))
					}
				}
				return EComplex{C: CRecordUpdate{Record: record, Updates: updates, Ty: e.Ty}}
			})
		})

	case *core.Assert:
		return l.atom(e.Expr, func(a Atom) Expr { return EComplex{C: CAssert{Expr: a, At: l.at(int(e.At.Line))}} })
	}
	panic(fmt.Sprintf("unknown expression %T", expr))
}

// recordOf returns the record type that the type of a record is.
func recordOf(ty types.Type) *symbol.Symbol { return ty.(types.TCon).Sym }

// variable returns the atom for something with a name.
//
// Until impls are passed along (plan step 3), the impl of a trait method is found
// from its first argument while the program runs. That needs a value of the type
// that the impl is for. For a method that does not start with one, the atom says
// which impl it is. If only the caller of the definition knows that, the backends
// have no way to find out yet.
func (l *lowerer) variable(e *core.Var) Atom {
	if e.Sym.Kind == symbol.Method {
		scheme := l.tree.SchemeOf(e.Sym)
		arg, _, ok := types.SplitFun(scheme.Ty)
		dispatches := ok && arg == types.Type(scheme.Params[0])
		switch by := e.Evidence[0].(type) {
		case *core.ByImpl:
			if e.ByType || !dispatches {
				return AImplRef{Method: e.Sym, Target: by.Impl.Target, Ty: e.Ty, Types: e.Types, Evidence: e.Evidence}
			}
		case core.Given:
			if !dispatches && l.prog.Missing[l.current] == nil {
				l.prog.Missing[l.current] = l.source.Report(diag.Errorf("Not supported yet", int(e.At.Line),
					"this use of '%s' works for every type with %s, and whoever uses it says which one. The compiler accepts that, but cannot make a program of it yet. Write the method for one type instead, in the form Type:%s", e.Sym.Name, e.Sym.Owner.Name, e.Sym.Name))
			}
		}
	}
	return AVar{Sym: e.Sym, Ty: e.Ty, Types: e.Types, Evidence: e.Evidence}
}

// let lowers a local definition. A value that nothing mentions is worked out
// anyway, since that can do something. A function is left out, and so is a value with a
// constraint: that does nothing (see core.Binding), and no use says which impl it needs.
func (l *lowerer) let(e *core.Let) Expr {
	rest := l.expr(e.Body) // first, because it can turn out that this mentions less
	if e.Group.Recursive {
		return l.letRec(e.Group.Bindings, rest)
	}
	b := e.Group.Bindings[0]
	let := ELet{Sym: b.Sym, Scheme: b.Scheme, PerUse: b.PerUse, Body: rest}
	if l.mentions[b.Sym] == 0 {
		if _, isFunction := b.Body.(*core.Lambda); isFunction || b.PerUse {
			l.count(b.Body, -1)
			return rest
		}
		let.Sym = symbol.NewLocal("_", diag.Span{})
	}
	value := l.expr(b.Body)
	if len(b.Scheme.Params) > 0 {
		switch value.(type) {
		case ELet, ELetRec:
			value = EComplex{C: CBlock{Body: value}}
		}
	}
	return bind(value, let)
}

// letRec lowers functions that use each other, or one that uses itself.
func (l *lowerer) letRec(group []*core.Binding, rest Expr) Expr {
	all := func(by int) {
		for _, b := range group {
			l.count(b.Body, by)
		}
	}
	all(-1)
	if !slices.ContainsFunc(group, func(b *core.Binding) bool { return l.mentions[b.Sym] > 0 }) {
		return rest
	}
	all(1)
	bindings := make([]RecBinding, len(group))
	for i, b := range group {
		bindings[i] = RecBinding{Sym: b.Sym, Scheme: b.Scheme, Bind: function(l.expr(b.Body))}
	}
	return ELetRec{Bindings: bindings, Body: rest}
}

// bind puts a let around an expression that can take several steps: the let binds
// the result of the last one.
func bind(value Expr, let ELet) Expr {
	switch v := value.(type) {
	case EAtom:
		let.Bind = CAtom{A: v.A}
	case EComplex:
		let.Bind = v.C
	case ELet:
		v.Body = bind(v.Body, let)
		return v
	case ELetRec:
		v.Body = bind(v.Body, let)
		return v
	}
	return let
}

// Unfold returns a let whose value is a block as a chain of lets. The steps of the
// block lose the scope that their types need, so this is only for backends that do
// not look at type parameters.
func Unfold(let ELet) (Expr, bool) {
	block, ok := let.Bind.(CBlock)
	if !ok {
		return nil, false
	}
	return bind(block.Body, let), true
}

// atom lowers an expression to an atom, inserting let bindings for complex
// subexpressions. It calls the continuation with the atom and builds up the let
// chain.
func (l *lowerer) atom(expr core.Expr, k func(Atom) Expr) Expr {
	value := l.expr(expr)
	if a, ok := value.(EAtom); ok {
		return k(a.A)
	}
	tmp := l.fresh("t")
	return bind(value, ELet{Sym: tmp, Scheme: types.Scheme{Ty: expr.Type()}, Body: k(AVar{Sym: tmp, Ty: expr.Type()})})
}

// atoms does the same for several expressions, from left to right.
func (l *lowerer) atoms(exprs []core.Expr, k func([]Atom) Expr) Expr {
	atoms := make([]Atom, 0, len(exprs))
	var next func(i int) Expr
	next = func(i int) Expr {
		if i == len(exprs) {
			return k(atoms)
		}
		return l.atom(exprs[i], func(a Atom) Expr {
			atoms = append(atoms, a)
			return next(i + 1)
		})
	}
	return next(0)
}

// ---------------------------------------------------------------------------
// Patterns
// ---------------------------------------------------------------------------

func lowerPattern(pat core.Pattern) Pattern {
	switch p := pat.(type) {
	case *core.PUnit:
		return PUnit{}
	case *core.PVar:
		return PVar{Sym: p.Sym, Ty: p.Ty}
	case *core.PInt:
		return PInt{Value: p.Value}
	case *core.PFloat:
		return PFloat{Value: p.Value}
	case *core.PString:
		return PString{Value: p.Value}
	case *core.PBool:
		return PBool{Value: p.Value}
	case *core.PNil:
		return PNil{}
	case *core.PCons:
		return PCons{Head: lowerPattern(p.Head), Tail: lowerPattern(p.Tail)}
	case *core.PTuple:
		return PTuple{Pats: lowerPatterns(p.Items)}
	case *core.PCtor:
		return PCtor{Sym: p.Sym, Args: lowerPatterns(p.Args)}
	case *core.PRecord:
		fields := make([]PRecordField, len(p.Fields))
		for i, f := range p.Fields {
			fields[i] = PRecordField{Name: f.Name, Pat: lowerPattern(f.Pat)}
		}
		return PRecord{Type: recordOf(p.Ty), Fields: fields}
	}
	return PWild{}
}

func lowerPatterns(pats []core.Pattern) []Pattern {
	out := make([]Pattern, len(pats))
	for i, p := range pats {
		out[i] = lowerPattern(p)
	}
	return out
}
