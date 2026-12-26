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

// Lower turns a typed program into IR. With tests, the result has the tests of the entry
// module. Otherwise it starts with its main, if the type checker was asked for that.
func Lower(p *core.Program, tests bool) *Program {
	entry := p.Entries[0]
	l := &lowerer{
		entry:     entry.Source,
		tree:      p,
		params:    map[*symbol.Symbol]int{},
		slots:     map[*symbol.Symbol]int{},
		impls:     map[*core.Impl]*Impl{},
		dicts:     newDicts(),
		constants: map[*symbol.Symbol]bool{},
	}
	var used []*core.Module
	for _, m := range p.Modules {
		if !m.Source.ForTests || tests {
			used = append(used, m)
		}
	}
	l.prepare(used)
	var declared, traits, impls, constants, last []Decl
	var functions []*Func
	for _, m := range used {
		l.source = m.Source
		for _, t := range Types(m) {
			declared = append(declared, t)
		}
		for _, e := range m.Externals {
			declared = append(declared, DExternal{Sym: e.Sym, Scheme: e.Scheme})
		}
		for _, t := range m.Traits {
			d := DTrait{Sym: t.Sym}
			for _, method := range t.Methods {
				d.Methods = append(d.Methods, MethodSlot{Sym: method.Sym, Scheme: method.Scheme, Params: l.slots[method.Sym]})
			}
			traits = append(traits, d)
		}
		for _, step := range m.Steps {
			if step.Impl != nil {
				impl := l.impls[step.Impl]
				impls = append(impls, DImpl{impl})
				for i, b := range step.Impl.Methods {
					functions = append(functions, l.method(impl, i, b))
				}
				continue
			}
			for _, b := range step.Group.Bindings {
				switch {
				case !l.constants[b.Sym]:
					functions = append(functions, l.function(b))
				case !b.PerUse: // otherwise it is _ = sort, of which nothing says what it sorts
					constants = append(constants, DConst{Sym: b.Sym, Scheme: b.Scheme, Body: l.body(b.Body)})
				}
			}
		}
	}
	prog := &Program{Tree: p, Tests: tests}
	if tests {
		l.source = entry.Source
		for _, t := range entry.Tests {
			last = append(last, DTest{Name: t.Name, Body: l.body(t.Body)})
		}
	} else if p.Start != nil {
		main, _ := l.callee(p.Start)
		prog.Start = &main
	}
	var declaredFunctions []Decl
	for _, g := range topLoops(functions) {
		declaredFunctions = append(declaredFunctions, DFuncs{*g})
	}
	dicts := make([]Decl, len(l.dicts.made))
	for i, d := range l.dicts.made {
		dicts[i] = DDict{d}
	}
	prog.Decls = slices.Concat(declared, traits, impls, declaredFunctions, dicts, constants, last)
	return prog
}

// lowerer holds the state of lowering a program.
type lowerer struct {
	tree   *core.Program
	entry  *modules.Module
	source *modules.Module // of the module that is being lowered

	// How many arguments every known function takes at once. A definition or local name that
	// is not here is a value. A constant that is worked out for each use takes 0
	params map[*symbol.Symbol]int
	slots  map[*symbol.Symbol]int // the same for the methods of dictionaries
	impls  map[*core.Impl]*Impl
	// The definitions at top level that are evaluated once, or not at all
	constants map[*symbol.Symbol]bool
	dicts     *dicts
}

// at says where a line of the module is. Only the file that the program starts
// with goes without its name.
func (l *lowerer) at(line int) string {
	file, n := l.source.Locate(line)
	if file == l.entry.Files[0] {
		return fmt.Sprintf("line %d", n)
	}
	return fmt.Sprintf("line %d of %s", n, file.Name)
}

// place says where something that can fail while the program runs is. It is "" in the standard library: what
// matters there is who called it, unless this is the module that is run or tested.
func (l *lowerer) place(at diag.Span) string {
	if l.source.ID.Package == symbol.StdPackage && l.source != l.entry || at.Line == 0 {
		return ""
	}
	return l.at(int(at.Line))
}

// fresh returns a new variable that the source does not have.
func (l *lowerer) fresh(name string) *symbol.Symbol { return symbol.NewLocal("_"+name, diag.Span{}) }

// Types returns the types of a module that exist in the generated code.
func Types(m *core.Module) []DType {
	// Companion files can also use these types. That of Std:Http.Client uses none, and a program can have the Request of Std:Http.Server too
	public := m.Source.Companion != nil && !m.ID.IsStd("Http.Client") || m.ID.IsStd(symbol.PreludePath) || m.ID.IsStd("Maybe") || m.ID.IsStd("Result")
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

// ---------------------------------------------------------------------------
// What is known before any body is looked at
// ---------------------------------------------------------------------------

// prepare finds out how many arguments everything takes that a module declares.
func (l *lowerer) prepare(used []*core.Module) {
	for _, m := range used {
		for _, t := range m.Types {
			for _, c := range t.Ctors {
				if len(c.Args) > 0 {
					l.params[c.Sym] = len(c.Args)
				}
			}
		}
		for _, t := range m.Traits {
			for _, method := range t.Methods {
				l.slots[method.Sym] = arity(method.Scheme.Ty)
			}
		}
		for _, e := range m.Externals {
			if n := arity(e.Scheme.Ty); n > 0 {
				l.params[e.Sym] = n
			}
		}
		for _, step := range m.Steps {
			if step.Impl != nil {
				impl := &Impl{Decl: step.Impl}
				for _, b := range step.Impl.Methods {
					name := step.Impl.Target.String() + ":" + b.Sym.Name
					s := &symbol.Symbol{Name: name, Kind: symbol.Value, Module: m.ID, Owner: step.Impl.Trait, Line: step.Impl.Line}
					impl.Methods = append(impl.Methods, s)
					l.params[s] = arity(b.Scheme.Ty)
				}
				l.impls[step.Impl] = impl
				continue
			}
			for _, b := range step.Group.Bindings {
				switch n := lambdas(b.Body); {
				case n > 0:
					l.params[b.Sym] = n
				case b.PerUse && b.Sym.Name != "_":
					l.params[b.Sym] = arity(b.Scheme.Ty)
				default:
					l.constants[b.Sym] = true
				}
			}
		}
	}
	// For the rest, one number depends on others: counter = next takes as many arguments as
	// every impl of next does, and an impl can itself be next = counter. So they all start as
	// high as their types allow, and go down until each fits those that it depends on. A
	// lower number never lets another one go up (see missing), so this ends, and the result
	// is the same in whatever order the definitions are looked at.
	for changed := true; changed; {
		changed = false
		reduce := func(counts map[*symbol.Symbol]int, s *symbol.Symbol, n int) {
			if n < counts[s] {
				counts[s], changed = n, true
			}
		}
		for _, m := range used {
			for _, step := range m.Steps {
				if step.Impl != nil {
					for i, b := range step.Impl.Methods {
						n := lambdas(b.Body) + l.missing(b)
						reduce(l.params, l.impls[step.Impl].Methods[i], n)
						reduce(l.slots, b.Sym, n)
					}
					continue
				}
				for _, b := range step.Group.Bindings {
					if b.PerUse && !l.constants[b.Sym] {
						reduce(l.params, b.Sym, l.missing(b))
					}
				}
			}
		}
	}
}

// arity returns how many arguments a function of a type takes, as far as the type
// shows.
func arity(ty types.Type) int {
	n := 0
	for _, result, ok := types.SplitFun(ty); ok; _, result, ok = types.SplitFun(result) {
		n++
	}
	return n
}

// lambdas returns how many parameters a definition is written with.
func lambdas(body core.Expr) int {
	n := 0
	for lambda, ok := body.(*core.Lambda); ok; lambda, ok = body.(*core.Lambda) {
		n, body = n+1, lambda.Body
	}
	return n
}

// missing returns how many more parameters a definition that is evaluated for each use can
// have. In
//
//	impl Show Card where
//	    show = showCard
//
// the body is a known function that lacks arguments, and evaluating it does nothing. So
// this is the same as show a = showCard a, and then everything that calls show can do so
// with its argument. If any function in the body takes fewer arguments, the result is the
// same or lower, never higher.
func (l *lowerer) missing(b *core.Binding) int {
	body := b.Body
	for lambda, ok := body.(*core.Lambda); ok; lambda, ok = body.(*core.Lambda) {
		body = lambda.Body
	}
	args := 0
	for app, ok := body.(*core.App); ok; app, ok = body.(*core.App) {
		switch arg := app.Arg.(type) {
		case *core.Int, *core.Float, *core.String, *core.Bool, *core.Unit:
		case *core.Var:
			if n, known := l.known(arg); known && n == 0 {
				return 0 // this is worked out for each use too
			}
		default:
			return 0
		}
		args, body = args+1, app.Func
	}
	if v, ok := body.(*core.Var); ok {
		if n, _ := l.known(v); n > args {
			return min(n-args, arity(b.Body.Type())-lambdas(b.Body))
		}
	}
	return 0
}

// known returns how many arguments something takes that has a name, if it is a known
// function.
func (l *lowerer) known(v *core.Var) (int, bool) {
	switch {
	case v.Sym.Kind == symbol.Method:
		if by, ok := v.Evidence[0].(*core.ByImpl); ok {
			return l.params[l.impls[by.Impl].Methods[methodIndex(by.Impl, v.Sym)]], true
		}
		return l.slots[v.Sym], true
	case v.Sym.Kind == symbol.Builtin, isFromInt(v.Sym):
		return 1, true
	}
	n, ok := l.params[v.Sym]
	return n, ok
}

// isFromInt reports whether something is fromInt of Std:Math. It is declared as an external,
// but works like a method of Num.
func isFromInt(s *symbol.Symbol) bool { return s.Kind == symbol.External && s.IsStd("Math", "fromInt") }

func methodIndex(impl *core.Impl, method *symbol.Symbol) int {
	return slices.IndexFunc(impl.Methods, func(b *core.Binding) bool { return b.Sym == method })
}

// callee returns a known function together with the types and the dictionaries of one use.
func (l *lowerer) callee(v *core.Var) (Callee, bool) {
	n, known := l.known(v)
	if !known {
		return Callee{}, false
	}
	c := Callee{Sym: v.Sym, Types: v.Types, Params: n}
	if v.Sym == symbol.Error || v.Sym == symbol.Todo {
		c.At = l.place(v.At)
	}
	evidence := v.Evidence
	if isFromInt(v.Sym) {
		c.Of, evidence = l.dicts.of(evidence[0], l), nil
	} else if v.Sym.Kind == symbol.External { // host code does not get any
		evidence = nil
	}
	if v.Sym.Kind == symbol.Method {
		if by, ok := evidence[0].(*core.ByImpl); ok {
			c.Sym = l.impls[by.Impl].Methods[methodIndex(by.Impl, v.Sym)]
			c.Types = slices.Concat(by.Types, v.Types[1:])
			evidence = slices.Concat(by.Needs, evidence[1:])
		} else {
			c.Of = l.dicts.of(evidence[0], l)
			evidence = evidence[1:]
		}
	}
	for _, e := range evidence {
		c.Dicts = append(c.Dicts, l.dicts.of(e, l))
	}
	return c, true
}

// ---------------------------------------------------------------------------
// Definitions
// ---------------------------------------------------------------------------

// body lowers the value of a constant, or a test.
func (l *lowerer) body(e core.Expr) Expr { return loopsIn(sweep(l.expr(e))) }

// function lowers a definition at top level that is a function.
func (l *lowerer) function(b *core.Binding) *Func {
	f := l.makeFunction(&Func{Sym: b.Sym, Scheme: b.Scheme}, b.Body, l.params[b.Sym])
	f.Body = sweep(f.Body)
	return f
}

// method lowers a method of an impl. Its function has the type parameters and constraints
// of the impl, and after those its own.
func (l *lowerer) method(impl *Impl, i int, b *core.Binding) *Func {
	of := impl.Decl.Scheme
	f := l.makeFunction(&Func{
		Sym: impl.Methods[i],
		Scheme: types.Scheme{
			Params:      slices.Concat(of.Params, b.Scheme.Params),
			Constraints: slices.Concat(of.Constraints, b.Scheme.Constraints),
			Ty:          b.Scheme.Ty,
		},
		Impl:   impl,
		Method: b.Sym,
	}, b.Body, l.params[impl.Methods[i]])
	f.Body = sweep(f.Body)
	return f
}

// makeFunction completes a function with a certain number of parameters.
func (l *lowerer) makeFunction(f *Func, body core.Expr, params int) *Func {
	for _, c := range f.Scheme.Constraints {
		f.Dicts = append(f.Dicts, DictParam{Sym: l.dicts.param(c), Constraint: c})
	}
	if len(f.Dicts) > 0 {
		l.dicts.enter(f.Dicts)
	}
	f.Params, f.Body = l.lambda(body, params)
	if len(f.Dicts) > 0 {
		f.Body = l.dicts.leave(sweep(f.Body))
	}
	return f
}

// lambda lowers a function. If it has more parameters than lambdas, the rest are passed on
// to what the innermost one returns, see missing.
func (l *lowerer) lambda(body core.Expr, params int) ([]Param, Expr) {
	list := make([]Param, 0, params)
	ty := body.Type()
	for len(list) < params {
		param, result, _ := types.SplitFun(ty)
		p := Param{Ty: param}
		if lambda, ok := body.(*core.Lambda); ok {
			p.Sym, body = lambda.Param, lambda.Body
		} else {
			p.Sym = l.fresh("a")
			arg := &core.Var{Node: core.Node{Ty: param, At: body.Place()}, Sym: p.Sym}
			body = &core.App{Node: core.Node{Ty: result, At: body.Place()}, Func: body, Arg: arg}
		}
		ty = result
		list = append(list, p)
	}
	return list, l.expr(body)
}

// let lowers a local definition. What nothing mentions is removed later, see sweep. That
// includes a value with a constraint, such as let f = sort in 1, for which no use says which
// impl it needs: it is a function without parameters.
func (l *lowerer) let(e *core.Let) Expr {
	for _, b := range e.Group.Bindings { // so that mentions find them
		if n := lambdas(b.Body); n > 0 {
			l.params[b.Sym] = n
		} else if b.PerUse {
			l.params[b.Sym] = l.missing(b)
		}
	}
	b := e.Group.Bindings[0]
	if _, isFunction := l.params[b.Sym]; isFunction {
		functions := EFuncs{}
		for _, b := range e.Group.Bindings {
			f := l.makeFunction(&Func{Sym: b.Sym, Scheme: b.Scheme}, b.Body, l.params[b.Sym])
			functions.Groups = append(functions.Groups, &FuncGroup{Funcs: []*Func{f}})
		}
		functions.Body = l.expr(e.Body)
		return functions
	}
	value := l.expr(b.Body)
	let := ELet{Sym: b.Sym, Scheme: b.Scheme, Body: l.expr(e.Body)}
	if len(b.Scheme.Params) > 0 {
		switch value.(type) {
		case ELet, EFuncs, ELetDict:
			value = EComplex{C: CBlock{Body: value}}
		}
	}
	return bind(value, let)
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
	case EFuncs:
		v.Body = bind(v.Body, let)
		return v
	default: // functions make dictionaries later, see makeFunction, and there are no jumps yet
		panic(fmt.Sprintf("a let of %T", value))
	}
	// let x = f y in x ends with the call of f. If the type of x is general, the types in the
	// value become those that this use has
	if result, ok := let.Body.(EAtom); ok {
		if v, ok := result.A.(AVar); ok && v.Sym == let.Sym {
			value := Expr(EComplex{C: let.Bind})
			if block, ok := let.Bind.(CBlock); ok {
				value = block.Body
			}
			if len(v.Types) > 0 {
				value = withTypes(value, let.Scheme.Params, v.Types)
			}
			return value
		}
	}
	return let
}

// doesNothing reports whether evaluating something only makes a value.
func doesNothing(c CExpr) bool {
	switch c.(type) {
	case CAtom, CPartial, CLambda, CRecord, CFieldAccess, CRecordUpdate, CList, CTuple, CPosition, CSameCtor:
		return true
	}
	return false
}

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
		callee, known := l.callee(e)
		switch {
		case !known:
			return EAtom{A: AVar{Sym: e.Sym, Ty: e.Ty, Types: e.Types}}
		case callee.Params == 0:
			return EComplex{C: CCall{Callee: callee, Ty: e.Ty}}
		}
		return EAtom{A: AFunc{Callee: callee, Ty: e.Ty}}

	case *core.Lambda:
		params, body := l.lambda(e, lambdas(e))
		return EComplex{C: CLambda{Params: params, Body: body, Ty: e.Ty}}
	case *core.App:
		return l.application(e, func(f function, arg Atom) Expr { return EComplex{C: f.applied(arg, e.Ty)} })
	case *core.Let:
		return l.let(e)
	case *core.If:
		if c, ok := e.Cond.(*core.Binary); ok && core.Orders(c.Op) && !core.ComparesDirectly(c.Op, c.Left.Type()) {
			return l.expr(l.ordering(c, e.Node, e.Then, e.Else))
		}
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
		if slices.Contains(comparisons, e.Op) && !core.ComparesDirectly(e.Op, e.Left.Type()) {
			return l.expr(l.comparison(e))
		}
		return l.atom(e.Left, func(left Atom) Expr {
			return l.atom(e.Right, func(right Atom) Expr {
				if e.NaNLast {
					return l.nanLast(e.Op, left, right)
				}
				op := CBinop{Op: e.Op, Left: left, Right: right, Ty: e.Ty, Num: l.number(e.Evidence)}
				if e.Op == "Div" || e.Op == "Mod" {
					op.At = l.place(e.At)
				}
				return EComplex{C: op}
			})
		})
	case *core.Negate:
		return l.atom(e.Expr, func(a Atom) Expr {
			return EComplex{C: CUnaryMinus{Expr: a, Ty: e.Ty, Num: l.number(e.Evidence)}}
		})

	case *core.List:
		return l.atoms(e.Items, func(items []Atom) Expr { return EComplex{C: CList{Items: items, Ty: e.Ty}} })
	case *core.Tuple:
		return l.atoms(e.Items, func(items []Atom) Expr { return EComplex{C: CTuple{Items: items, Ty: e.Ty}} })
	case *core.Interp:
		return l.atoms(l.shown(e), func(parts []Atom) Expr { return EComplex{C: CStringInterp{Parts: parts}} })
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
		if e.Show != nil {
			return l.assertion(e, e.Expr.(*core.Binary))
		}
		return l.atom(e.Expr, func(a Atom) Expr { return EComplex{C: CAssert{Expr: a, At: l.at(int(e.At.Line))}} })
	case *core.Position:
		return l.atom(e.Value, func(a Atom) Expr { return EComplex{C: CPosition{Value: a}} })
	case *core.SameCtor:
		return l.atoms([]core.Expr{e.Left, e.Right}, func(a []Atom) Expr { return EComplex{C: CSameCtor{Left: a[0], Right: a[1]}} })
	}
	panic(fmt.Sprintf("unknown expression %T", expr))
}

// assertion lowers an assert that compares two values, and shows them if it fails:
//
//	let left = a in let right = b in if left == right then () else assert(false, show left, show right)
func (l *lowerer) assertion(e *core.Assert, b *core.Binary) Expr {
	named := func(name string, value core.Expr, k func(core.Expr) Expr) Expr {
		s, node := l.fresh(name), core.Node{Ty: value.Type(), At: value.Place()}
		return bind(l.expr(value), ELet{Sym: s, Scheme: types.Scheme{Ty: node.Ty}, Body: k(&core.Var{Node: node, Sym: s})})
	}
	return named("left", b.Left, func(left core.Expr) Expr {
		return named("right", b.Right, func(right core.Expr) Expr {
			compared := *b
			compared.Left, compared.Right = left, right
			return l.atom(&compared, func(is Atom) Expr {
				areTexts := core.Equal(left.Type(), types.TString)
				texts := []core.Expr{left, right}
				for i, value := range texts {
					if !areTexts {
						texts[i] = applied(l.methodFor(e.Show, value.Type(), value.Place()), value)
					}
				}
				failed := l.atoms(texts, func(values []Atom) Expr {
					return EComplex{C: CAssert{Expr: is, At: l.at(int(e.At.Line)), Values: values, AreTexts: areTexts}}
				})
				return EComplex{C: CIf{Cond: is, Then: EAtom{A: AUnit{}}, Else: failed, Ty: types.TUnit}}
			})
		})
	})
}

// methodFor returns the only method of a trait, for the type that evidence proves it for.
func (l *lowerer) methodFor(evidence core.Evidence, ty types.Type, at diag.Span) core.Expr {
	method := l.tree.TraitOf(core.TraitOf(evidence)).Methods[0]
	self := []types.Type{ty}
	return &core.Var{
		Node: core.Node{Ty: types.Substitute(method.Scheme.Ty, method.Scheme.Params, self), At: at},
		Sym:  method.Sym, Types: self, Evidence: []core.Evidence{evidence},
	}
}

// applied applies a function to arguments.
func applied(f core.Expr, args ...core.Expr) core.Expr {
	for _, arg := range args {
		_, result, _ := types.SplitFun(f.Type())
		f = &core.App{Node: core.Node{Ty: result, At: f.Place().To(arg.Place())}, Func: f, Arg: arg}
	}
	return f
}

// shown returns the parts of a string as texts: show x for each x that is no String.
func (l *lowerer) shown(e *core.Interp) []core.Expr {
	parts := slices.Clone(e.Parts)
	for i, part := range parts {
		if e.Shows[i] != nil {
			parts[i] = applied(l.methodFor(e.Shows[i], part.Type(), part.Place()), part)
		}
	}
	return parts
}

var comparisons = []string{"Eq", "Neq", "Lt", "Gt", "Leq", "Geq"}

// comparison returns what an operator means that uses an impl: x == y is eq x y, and x < y is
// true if compare x y is LT.
func (l *lowerer) comparison(e *core.Binary) core.Expr {
	boolean := core.Node{Ty: types.TBool, At: e.At}
	if e.Op == "Eq" || e.Op == "Neq" {
		equal := applied(l.methodFor(e.Evidence, e.Left.Type(), e.Left.Place()), e.Left, e.Right)
		if e.Op == "Eq" {
			return equal
		}
		return applied(&core.Var{Node: core.Node{Ty: types.TFun(types.TBool, types.TBool), At: e.At}, Sym: symbol.Not}, equal)
	}
	return l.ordering(e, boolean, &core.Bool{Node: boolean, Value: true}, &core.Bool{Node: boolean, Value: false})
}

// ordering returns a match that goes on with one of two expressions, depending on what an operator
// such as < says.
func (l *lowerer) ordering(e *core.Binary, result core.Node, yes, no core.Expr) core.Expr {
	compared := applied(l.methodFor(e.Evidence, e.Left.Type(), e.Left.Place()), e.Left, e.Right)
	// One ordering gives one answer, and the other two the other
	ctors := l.tree.TypeOf(recordOf(compared.Type())).Ctors // LT, EQ, GT
	ctor, is, isNot := ctors[0], yes, no
	switch e.Op {
	case "Gt":
		ctor = ctors[2]
	case "Leq":
		ctor, is, isNot = ctors[2], no, yes
	case "Geq":
		is, isNot = no, yes
	}
	ordering := core.Node{Ty: compared.Type(), At: e.At}
	return &core.Match{Node: result, Scrutinee: compared, Arms: []core.Arm{
		{Pat: &core.PCtor{Node: ordering, Sym: ctor.Sym}, Body: is},
		{Pat: &core.PWild{Node: ordering}, Body: isNot},
	}}
}

// nanLast returns what an operator says about two Floats if it goes by compare (see
// core.Binary.NaNLast). If the numbers are none, the second question decides: one of them is NaN then.
//
//	x < y    if x >= y then false else x == x
//	x <= y   if x <= y then true else y != y
func (l *lowerer) nanLast(op string, x, y Atom) Expr {
	compared := func(op string, x, y Atom) CExpr { return CBinop{Op: op, Left: x, Right: y, Ty: types.TBool} }
	c, otherwise := CExpr(nil), CExpr(nil)
	switch op {
	case "Lt":
		c, otherwise = compared("Geq", x, y), compared("Eq", x, x)
	case "Gt":
		c, otherwise = compared("Leq", x, y), compared("Eq", y, y)
	case "Leq":
		c, otherwise = compared("Leq", x, y), compared("Neq", y, y)
	case "Geq":
		c, otherwise = compared("Geq", x, y), compared("Neq", x, x)
	}
	tmp := l.fresh("t")
	return ELet{Sym: tmp, Scheme: types.Scheme{Ty: types.TBool}, Bind: c, Body: EComplex{C: CIf{
		Cond: AVar{Sym: tmp, Ty: types.TBool},
		Then: EAtom{A: ABool{Value: op == "Leq" || op == "Geq"}},
		Else: EComplex{C: otherwise}, Ty: types.TBool,
	}}}
}

// recordOf returns the record type that the type of a record is.
func recordOf(ty types.Type) *symbol.Symbol { return ty.(types.TCon).Sym }

// number returns the dictionary for arithmetic on a type parameter, or nil if the type is
// known.
func (l *lowerer) number(evidence core.Evidence) *symbol.Symbol {
	if given, ok := evidence.(core.Given); ok {
		return l.dicts.of(given, l)
	}
	return nil
}

// function is what stands before an argument: a function value, or a known function that
// lacks arguments. Giving it fewer than it needs does nothing. So the call can wait until
// the others are worked out, and then take all of them at once.
type function struct {
	value Atom // or nil
	Callee
	args []Atom
}

// applied returns the application to one more argument, with a result of type ty.
func (f function) applied(arg Atom, ty types.Type) CExpr {
	args := slices.Concat(f.args, []Atom{arg})
	switch {
	case f.value != nil:
		return CApp{Func: f.value, Arg: arg, Ty: ty}
	case len(args) < f.Params:
		return CPartial{Callee: f.Callee, Args: args, Ty: ty}
	}
	return CCall{Callee: f.Callee, Args: args, Ty: ty}
}

// application lowers the parts of an application, in the order in which they have to be
// evaluated.
func (l *lowerer) application(e *core.App, k func(function, Atom) Expr) Expr {
	if e.Pipe {
		return l.atom(e.Arg, func(arg Atom) Expr {
			return l.toCall(e.Func, func(f function) Expr { return k(f, arg) })
		})
	}
	return l.toCall(e.Func, func(f function) Expr {
		return l.atom(e.Arg, func(arg Atom) Expr { return k(f, arg) })
	})
}

// toCall lowers an expression that is applied to an argument.
func (l *lowerer) toCall(expr core.Expr, k func(function) Expr) Expr {
	switch e := expr.(type) {
	case *core.Var:
		if callee, known := l.callee(e); known && callee.Params > 0 {
			return k(function{Callee: callee})
		}
	case *core.App:
		return l.application(e, func(f function, arg Atom) Expr {
			switch c := f.applied(arg, e.Ty).(type) {
			case CPartial:
				return k(function{Callee: c.Callee, args: c.Args})
			default:
				tmp := l.fresh("t")
				return ELet{Sym: tmp, Scheme: types.Scheme{Ty: e.Ty}, Bind: c, Body: k(function{value: AVar{Sym: tmp, Ty: e.Ty}})}
			}
		})
	}
	return l.atom(expr, func(a Atom) Expr { return k(function{value: a}) })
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
		return PNil{Ty: p.Ty}
	case *core.PCons:
		return PCons{Head: lowerPattern(p.Head), Tail: lowerPattern(p.Tail), Ty: p.Ty}
	case *core.PTuple:
		return PTuple{Pats: lowerPatterns(p.Items), Ty: p.Ty}
	case *core.PCtor:
		return PCtor{Sym: p.Sym, Args: lowerPatterns(p.Args), Ty: p.Ty}
	case *core.PRecord:
		fields := make([]PRecordField, len(p.Fields))
		for i, f := range p.Fields {
			fields[i] = PRecordField{Name: f.Name, Pat: lowerPattern(f.Pat)}
		}
		return PRecord{Type: recordOf(p.Ty), Fields: fields, Ty: p.Ty}
	case *core.POr:
		return POr{Alts: lowerPatterns(p.Alts)}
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
