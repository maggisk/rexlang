package core

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// Verify checks that a program makes sense: that types fit together wherever
// values go, that everything is defined where it is used, and that evidence
// proves what it claims to. The result is nil for every tree that the type checker
// makes. It is slow compared to building the tree, so only tests ask for it.
//
// It knows the rules of the tree and nothing about how the type checker works. In
// particular it does not ask whether a program is one that Rex accepts. It takes
// what definitions say about their types as given while it looks at bodies, and
// compares every body with that. So it does not notice another literal of the same type,
// or that Var.ByType is lost. That constants come after what they need through evidence is
// checked in the IR.
func Verify(p *Program) (err error) {
	v := &verifier{
		Scope:   NewScope(p),
		bound:   map[*symbol.Symbol]bool{},
		steps:   map[*symbol.Symbol]int{},
		prelude: map[string]*symbol.Symbol{},
	}
	defer func() { // something is missing in the tree, such as an expression
		if r := recover(); r != nil {
			err = fmt.Errorf("%s: %s: %v", v.current.ID, v.where, r)
		}
	}()
	for i, m := range p.Modules {
		v.Module, v.current = i, m
		v.declarations(m)
		for _, t := range m.Traits {
			if t.Sym.Module.IsStd(symbol.PreludePath) {
				v.prelude[t.Sym.Name] = t.Sym
			}
		}
	}
	if len(v.problems) > 0 { // what follows relies on the declarations
		return v.result()
	}
	for i, m := range p.Modules {
		v.Module, v.current = i, m
		for j, step := range m.Steps {
			v.at = j
			v.step(step)
		}
	}
	for _, m := range p.Modules {
		v.Module, v.current = len(p.Modules), m // a test can import later modules
		for _, t := range m.Tests {
			v.where = fmt.Sprintf("test %q", t.Name)
			v.at = len(m.Steps)
			v.expr(t.Body)
		}
		if len(m.Tests) > 0 && !slices.Contains(p.Entries, m) {
			v.fail(nil, "it has tests, but is no entry module")
		}
	}
	for _, m := range p.Entries {
		if !slices.Contains(p.Modules, m) {
			v.where, v.current = "entry modules", m
			v.fail(nil, "this one is not in the program")
		}
	}
	if p.Start != nil {
		v.where, v.current = "start", p.Entries[0]
		v.at = len(v.current.Steps)
		if p.Start.Sym.Kind != symbol.Value || p.Start.Sym.Module != v.current.ID {
			v.fail(p.Start, "the program starts in another module")
		}
		v.expr(p.Start)
		v.equal(p.Start, "main", types.TFun(types.TList(types.TString), types.TInt), p.Start.Ty)
	}
	return v.result()
}

func (v *verifier) result() error {
	if len(v.problems) == 0 {
		return nil
	}
	const most = 10
	if n := len(v.problems); n > most {
		v.problems = append(v.problems[:most], fmt.Sprintf("and %d more", n-most))
	}
	return errors.New(strings.Join(v.problems, "\n"))
}

type verifier struct {
	*Scope
	current *Module
	where   string                    // the definition that is being looked at
	bound   map[*symbol.Symbol]bool   // what was defined or bound already
	steps   map[*symbol.Symbol]int    // the number of the step that defines something
	at      int                       // the number of this step
	within  diag.Span                 // the expression that this one is in
	prelude map[string]*symbol.Symbol // the traits of the Prelude

	problems []string
}

// fail reports a problem. at is an expression or a pattern, or nil.
func (v *verifier) fail(at interface{ Place() diag.Span }, format string, args ...any) {
	place := v.current.ID.String()
	if at != nil && v.current.Source != nil {
		file, line := v.current.Source.Locate(int(at.Place().Line))
		place = fmt.Sprintf("%s:%d:%d", file.Name, line, at.Place().Col)
	}
	v.problems = append(v.problems, fmt.Sprintf("%s: %s: %s", place, v.where, fmt.Sprintf(format, args...)))
}

func (v *verifier) check(at interface{ Place() diag.Span }, err error) {
	if err != nil {
		v.fail(at, "%v", err)
	}
}

// equal requires that two types are the same.
func (v *verifier) equal(at interface{ Place() diag.Span }, what string, want, got types.Type) {
	if !Equal(want, got) {
		s := show(want, got)
		v.fail(at, "%s should be %s, but is %s", what, s[0], s[1])
	}
}

// ---------------------------------------------------------------------------
// Declarations
// ---------------------------------------------------------------------------

func (v *verifier) declarations(m *Module) {
	for _, t := range m.Types {
		v.where = "type " + t.Sym.Name
		v.defines(t.Sym, symbol.Type)
		v.check(nil, v.Own(t.Params))
		leave := v.Enter(t.Params, nil)
		if t.Record && len(t.Ctors) != 1 || t.External && len(t.Ctors) > 0 {
			v.fail(nil, "wrong number of constructors: %d", len(t.Ctors))
		}
		for _, c := range t.Ctors {
			if c.Sym.Owner != t.Sym || c.Sym.Kind != symbol.Constructor {
				v.fail(nil, "%s is no constructor of it", c.Sym.Name)
			}
			if t.Record && len(c.Fields) != len(c.Args) || !t.Record && len(c.Fields) > 0 {
				v.fail(nil, "the fields of %s do not fit its arguments", c.Sym.Name)
			}
			for _, arg := range c.Args {
				v.check(nil, v.Valid(arg))
			}
		}
		leave()
	}
	for _, t := range m.Traits {
		v.where = "trait " + t.Sym.Name
		v.defines(t.Sym, symbol.Trait)
		for _, method := range t.Methods {
			v.where = "trait " + t.Sym.Name + ", " + method.Sym.Name
			s := method.Scheme
			if method.Sym.Owner != t.Sym || method.Sym.Kind != symbol.Method {
				v.fail(nil, "this is no method of it")
			}
			if len(s.Params) == 0 || len(s.Constraints) == 0 || s.Constraints[0] != (types.Constraint{Trait: t.Sym, Param: s.Params[0]}) {
				v.fail(nil, "the first constraint is not that the first parameter has the trait")
				continue
			}
			if slices.ContainsFunc(s.Constraints[1:], func(c types.Constraint) bool { return c.Param == s.Params[0] }) {
				v.fail(nil, "another constraint is about the parameter of the trait")
			}
			v.scheme(s)()
		}
	}
	for _, e := range m.Externals {
		v.where = "external " + e.Sym.Name
		v.defines(e.Sym, symbol.External)
		v.scheme(e.Scheme)()
	}
	for i, step := range m.Steps {
		if (step.Group == nil) == (step.Impl == nil) {
			v.fail(nil, "a step is neither a group nor an impl")
		}
		if step.Group != nil {
			for _, b := range step.Group.Bindings {
				v.where = b.Sym.Name
				v.defines(b.Sym, symbol.Value)
				v.steps[b.Sym] = i
			}
		}
	}
}

// defines notes that the module declares something at top level.
func (v *verifier) defines(s *symbol.Symbol, kind symbol.Kind) {
	if s.Module != v.current.ID || s.Kind != kind {
		v.fail(nil, "the symbol belongs to something else")
	}
	if v.bound[s] {
		v.fail(nil, "defined twice")
	}
	v.bound[s] = true
}

// scheme checks the type of something general, and brings its parameters and
// constraints into scope until the result is called.
func (v *verifier) scheme(s types.Scheme) (leave func()) {
	v.check(nil, v.Own(s.Params))
	for i, c := range s.Constraints {
		if !slices.Contains(s.Params, c.Param) {
			v.fail(nil, "a constraint is about a parameter that it does not have")
		}
		if slices.Contains(s.Constraints[:i], c) {
			v.fail(nil, "a constraint is there twice")
		}
		if _, err := v.Trait(c.Trait); err != nil {
			v.fail(nil, "%v", err)
		}
	}
	for _, p := range s.Params {
		if !occurs(p, s.Ty) {
			v.fail(nil, "the type parameter %s is not in the type, so no use could decide it", show(p)[0])
		}
	}
	leave = v.Enter(s.Params, s.Constraints)
	v.check(nil, v.Valid(s.Ty))
	return leave
}

func occurs(p *types.Param, in types.Type) bool {
	if con, ok := in.(types.TCon); ok {
		return slices.ContainsFunc(con.Args, func(arg types.Type) bool { return occurs(p, arg) })
	}
	return in == types.Type(p)
}

func (v *verifier) step(step Step) {
	if step.Group != nil {
		v.where = step.Group.Bindings[0].Sym.Name
		v.group(step.Group, true)
		return
	}
	impl := step.Impl
	name := "impl " + impl.Trait.Name + " " + impl.Target.String()
	v.where = name
	trait, err := v.Trait(impl.Trait)
	if err != nil || trait == nil {
		v.fail(nil, "there is no such trait")
		return
	}
	if v.Impl(impl.Trait, impl.Target) != impl {
		v.fail(nil, "there is another one")
	}
	if homes := v.homesOf(impl); !slices.Contains(homes, v.current.ID) {
		v.fail(nil, "it belongs to %s", homes[0])
	}
	v.InDerived = impl.Derived
	defer func() { v.InDerived = false }()
	if con, ok := impl.Scheme.Ty.(types.TCon); !ok || con.Target() != impl.Target || !slices.EqualFunc(con.Args, impl.Scheme.Params, func(t types.Type, p *types.Param) bool { return t == types.Type(p) }) {
		v.fail(nil, "its type is %s", show(impl.Scheme.Ty)[0])
	}
	leave := v.scheme(impl.Scheme)
	defer leave()
	if len(impl.Methods) != len(trait.Methods) {
		v.fail(nil, "it has %d methods and the trait %d", len(impl.Methods), len(trait.Methods))
		return
	}
	for i, b := range impl.Methods {
		v.where = name + ", " + b.Sym.Name
		method := trait.Methods[i]
		if b.Sym != method.Sym {
			v.fail(nil, "this should be %s", method.Sym.Name)
		}
		// The type that the trait asks for, in terms of the parameters that the
		// method has here
		args := []types.Type{impl.Scheme.Ty}
		for _, p := range b.Scheme.Params {
			args = append(args, p)
		}
		if len(args) != len(method.Scheme.Params) {
			v.fail(nil, "it has %d type parameters, and in the trait %d with that of the trait", len(b.Scheme.Params), len(method.Scheme.Params))
			continue
		}
		v.equal(b.Body, "its type", types.Substitute(method.Scheme.Ty, method.Scheme.Params, args), b.Scheme.Ty)
		var want []types.Constraint
		for _, c := range method.Scheme.Constraints[1:] {
			want = append(want, types.Constraint{Trait: c.Trait, Param: b.Scheme.Params[slices.Index(method.Scheme.Params, c.Param)-1]})
		}
		if !slices.Equal(want, b.Scheme.Constraints) {
			v.fail(nil, "its constraints are not those of the trait")
		}
		v.binding(b)
		if _, isFunction := b.Body.(*Lambda); b.PerUse == isFunction {
			v.fail(nil, "PerUse is %v", b.PerUse)
		}
	}
}

// homesOf returns the modules that an impl can be in. If somebody wrote it, that is the one of its type or
// of its trait. If not, it is the later one of the two, since it refers to both. Tuples and functions
// belong to no module, so their impls are always with the trait.
func (v *verifier) homesOf(impl *Impl) []*symbol.Module {
	ofType, ofTrait := impl.Target.Type.Module, impl.Trait.Module
	switch {
	case ofType == nil:
		return []*symbol.Module{ofTrait}
	case impl.Derived && v.declared[impl.Target.Type] < v.declared[impl.Trait]:
		return []*symbol.Module{ofTrait}
	case impl.Derived:
		return []*symbol.Module{ofType}
	}
	return []*symbol.Module{ofType, ofTrait}
}

// group checks definitions. Local ones are in scope until the result is called.
func (v *verifier) group(g *Group, top bool) (leave func()) {
	if len(g.Bindings) == 0 || len(g.Bindings) > 1 && !g.Recursive {
		v.fail(nil, "a group of %d that is not recursive", len(g.Bindings))
	}
	enter := func() func() {
		locals := make([]*symbol.Symbol, 0, len(g.Bindings))
		for _, b := range g.Bindings {
			v.Locals[b.Sym] = b.Scheme
			locals = append(locals, b.Sym)
		}
		return func() {
			for _, s := range locals {
				delete(v.Locals, s)
			}
		}
	}
	if !top {
		for _, b := range g.Bindings {
			v.bind(b.Body, b.Sym)
		}
		if g.Recursive {
			leave = enter()
		}
	}
	for _, b := range g.Bindings {
		outer := v.where
		if !top {
			v.where += ", " + b.Sym.Name
		}
		v.binding(b)
		_, isFunction := b.Body.(*Lambda)
		if g.Recursive && !isFunction {
			v.fail(b.Body, "a constant in a recursive group")
		}
		if b.PerUse != (len(b.Scheme.Constraints) > 0 && !isFunction) {
			v.fail(b.Body, "PerUse is %v", b.PerUse)
		}
		v.where = outer
	}
	if !usesItself(g) && g.Recursive {
		v.fail(nil, "a recursive group with parts that do not use each other")
	} else if usesItself(g) && !g.Recursive {
		v.fail(nil, "it mentions itself, but is not recursive")
	}
	if !top && !g.Recursive {
		leave = enter()
	}
	return leave
}

// usesItself reports whether every binding of a group uses every other one, and itself,
// directly or through others.
func usesItself(g *Group) bool {
	index := make(map[*symbol.Symbol]int, len(g.Bindings))
	for i, b := range g.Bindings {
		index[b.Sym] = i
	}
	uses, usedBy := make([][]int, len(g.Bindings)), make([][]int, len(g.Bindings))
	for i, b := range g.Bindings {
		Walk(b.Body, func(e Expr) bool {
			if mentioned, ok := e.(*Var); ok {
				if j, ok := index[mentioned.Sym]; ok {
					uses[i] = append(uses[i], j)
					usedBy[j] = append(usedBy[j], i)
				}
			}
			return true
		})
	}
	// Everything leads to the first one, and that to everything
	for _, next := range [][][]int{uses, usedBy} {
		reached, queue := make(map[int]bool, len(next)), slices.Clone(next[0])
		for len(queue) > 0 {
			i := queue[len(queue)-1]
			if queue = queue[:len(queue)-1]; !reached[i] {
				reached[i] = true
				queue = append(queue, next[i]...)
			}
		}
		if len(reached) < len(g.Bindings) {
			return false
		}
	}
	return true
}

// place checks where something is in the source: in the expression that it is a part
// of. The result makes it the place that its own parts are in, until it is called.
func (v *verifier) place(of interface{ Place() diag.Span }) (leave func()) {
	at, outer := of.Place(), v.within
	before := func(line, col, otherLine, otherCol int32) bool {
		return line < otherLine || line == otherLine && col < otherCol
	}
	if at.Line < 1 || at.Col < 1 || !before(at.Line, at.Col, at.EndLine, at.EndCol) {
		v.fail(of, "%T has no place in the source: %v", of, at)
	} else if outer != (diag.Span{}) && (before(at.Line, at.Col, outer.Line, outer.Col) || before(outer.EndLine, outer.EndCol, at.EndLine, at.EndCol)) {
		v.fail(of, "%T is at %v, which is not in what it is a part of, at %v", of, at, outer)
	}
	v.within = at
	return func() { v.within = outer }
}

// bind notes that a local name gets its value. Each does so at one place.
func (v *verifier) bind(at interface{ Place() diag.Span }, s *symbol.Symbol) {
	if s.Kind != symbol.Local {
		v.fail(at, "%s is bound like a local variable", s.Name)
	}
	if v.bound[s] {
		v.fail(at, "%s is bound twice", s.Name)
	}
	v.bound[s] = true
}

func (v *verifier) binding(b *Binding) {
	leave := v.scheme(b.Scheme)
	defer leave()
	v.equal(b.Body, "the definition", b.Scheme.Ty, b.Body.Type())
	v.expr(b.Body)
}

// ---------------------------------------------------------------------------
// Expressions
// ---------------------------------------------------------------------------

func (v *verifier) expr(expr Expr) {
	defer v.place(expr)()
	if expr.Type() == nil {
		v.fail(expr, "%T has no type", expr)
		return
	}
	v.check(expr, v.Valid(expr.Type()))
	is := func(ty types.Type) {
		v.equal(expr, strings.TrimPrefix(fmt.Sprintf("%T", expr), "*core."), ty, expr.Type())
	}
	// part checks an expression that is in this one
	part := func(e Expr, ty types.Type, what string) {
		if e == nil {
			v.fail(expr, "%s is missing", what)
			return
		}
		v.equal(e, what, ty, e.Type())
		v.expr(e)
	}
	same := func(e Expr) types.Type { return e.Type() } // any type is fine

	switch e := expr.(type) {
	case *Int:
		is(types.TInt)
	case *Float:
		is(types.TFloat)
	case *String:
		is(types.TString)
	case *Bool:
		is(types.TBool)
	case *Unit:
		is(types.TUnit)

	case *Var:
		scheme, err := v.Lookup(e.Sym)
		if err != nil {
			v.fail(e, "%v", err)
			return
		}
		ty, err := v.Use(scheme, e.Types, e.Evidence)
		if err != nil {
			v.fail(e, "%s: %v", e.Sym.Name, err)
			return
		}
		v.equal(e, e.Sym.Name, ty, e.Ty)
		if e.Sym.Name == "_" {
			v.fail(e, "nothing can mention _")
		}
		if e.ByType && e.Sym.Kind != symbol.Method {
			v.fail(e, "%s is no method, so it cannot be Type:%s", e.Sym.Name, e.Sym.Name)
		}
		if step, ok := v.steps[e.Sym]; ok && e.Sym.Module == v.current.ID && step > v.at {
			v.fail(e, "%s comes later", e.Sym.Name)
		}

	case *Lambda:
		param, result, ok := types.SplitFun(e.Ty)
		if !ok {
			v.fail(e, "the type of a lambda is %s", show(e.Ty)[0])
			return
		}
		v.bind(e, e.Param)
		v.Locals[e.Param] = types.Scheme{Ty: param}
		part(e.Body, result, "the body of the lambda")
		delete(v.Locals, e.Param)

	case *App:
		fn, arg := e.Func.Place(), e.Arg.Place()
		if e.Pipe != (arg.Line < fn.Line || arg.Line == fn.Line && arg.Col < fn.Col) {
			v.fail(e, "Pipe is %v, but the function and the argument stand the other way round", e.Pipe)
		}
		part(e.Arg, same(e.Arg), "argument")
		part(e.Func, types.TFun(e.Arg.Type(), e.Ty), "function")

	case *Let:
		leave := v.group(e.Group, false)
		part(e.Body, e.Ty, "the result of let")
		leave()

	case *If:
		part(e.Cond, types.TBool, "condition")
		part(e.Then, e.Ty, "then")
		part(e.Else, e.Ty, "else")

	case *Match:
		part(e.Scrutinee, same(e.Scrutinee), "scrutinee")
		if len(e.Arms) == 0 {
			v.fail(e, "a match without arms")
		}
		for _, arm := range e.Arms {
			var names []*symbol.Symbol
			v.pattern(arm.Pat, e.Scrutinee.Type(), &names)
			part(arm.Body, e.Ty, "arm")
			for _, s := range names {
				delete(v.Locals, s)
			}
		}

	case *Binary:
		operand := same(e.Left)
		var needs *symbol.Symbol
		switch e.Op {
		case "Add", "Sub", "Mul", "Div":
			is(operand)
			needs = symbol.Num
		case "Mod":
			operand = types.TInt
			is(operand)
		case "Concat":
			operand = types.TString
			is(operand)
		case "Eq", "Neq":
			is(types.TBool)
			needs = v.prelude["Eq"]
		case "Lt", "Gt", "Leq", "Geq":
			is(types.TBool)
			needs = v.prelude["Ord"]
		case "Cons":
			is(types.TList(operand))
		default:
			v.fail(e, "unknown operator %s", e.Op)
		}
		if needs != nil {
			v.check(e, v.Proves(e.Evidence, needs, operand))
		} else if e.Evidence != nil {
			v.fail(e, "evidence that is not needed")
		}
		if e.NaNLast && !(Orders(e.Op) && Equal(operand, types.TFloat)) {
			v.fail(e, "NaNLast for %s of %s", e.Op, show(operand)[0])
		}
		part(e.Left, operand, "left side")
		if e.Op == "Cons" {
			operand = e.Ty
		}
		part(e.Right, operand, "right side")

	case *Negate:
		v.check(e, v.Proves(e.Evidence, symbol.Num, e.Ty))
		part(e.Expr, e.Ty, "operand")

	case *List:
		var elem types.Type
		if con, ok := e.Ty.(types.TCon); ok && con.Sym == symbol.List {
			elem = con.Args[0]
		} else {
			v.fail(e, "the type of a list is %s", show(e.Ty)[0])
			return
		}
		for _, item := range e.Items {
			part(item, elem, "element")
		}
	case *Tuple:
		items := make([]types.Type, len(e.Items))
		for i, item := range e.Items {
			items[i] = item.Type()
			part(item, items[i], "item")
		}
		is(types.TTuple(items))

	case *Record:
		info, args := v.record(e, e.Ty)
		if info == nil {
			return
		}
		seen := map[string]bool{}
		for _, f := range e.Fields {
			if ty := info.Field(f.Name, args); ty == nil || seen[f.Name] {
				v.fail(e, "field %s does not exist or is there twice", f.Name)
			} else {
				part(f.Value, ty, "field "+f.Name)
			}
			seen[f.Name] = true
		}
		if len(seen) != len(info.Ctors[0].Fields) {
			v.fail(e, "a field is missing")
		}
	case *Access:
		part(e.Record, same(e.Record), "record")
		if info, args := v.record(e, e.Record.Type()); info != nil {
			v.field(e, info, args, e.Field, e.Ty)
		}
	case *Update:
		part(e.Record, e.Ty, "record")
		if len(e.Changes) == 0 {
			v.fail(e, "an update without changes")
		}
		for _, c := range e.Changes {
			at := e.Ty
			for i, p := range c.Path {
				v.equal(e, "the record of "+p.Field, at, p.Record)
				info, args := v.record(e, p.Record)
				if info == nil {
					return
				}
				next := c.Value.Type()
				if i < len(c.Path)-1 {
					next = c.Path[i+1].Record
				}
				v.field(e, info, args, p.Field, next)
				at = next
			}
			part(c.Value, at, "new value")
		}

	case *Interp:
		is(types.TString)
		if len(e.Shows) != len(e.Parts) {
			v.fail(e, "%d pieces of evidence for %d parts", len(e.Shows), len(e.Parts))
			return
		}
		for i, p := range e.Parts {
			part(p, same(p), "part")
			if !Equal(p.Type(), types.TString) {
				v.check(p, v.Proves(e.Shows[i], v.prelude["Show"], p.Type()))
			} else if e.Shows[i] != nil {
				v.fail(p, "evidence for how to show a String")
			}
		}
	case *Assert:
		is(types.TUnit)
		part(e.Expr, types.TBool, "assertion")
		if e.Show != nil {
			if b, ok := e.Expr.(*Binary); !ok || !Compares(b.Op) {
				v.fail(e, "evidence for how to show the operands of something that compares nothing")
			} else {
				v.check(e, v.Proves(e.Show, v.prelude["Show"], b.Left.Type()))
			}
		}
	case *Position:
		is(types.TInt)
		v.hasCtors(e, e.Value.Type())
		part(e.Value, same(e.Value), "value")
	case *SameCtor:
		is(types.TBool)
		v.hasCtors(e, e.Left.Type())
		part(e.Left, same(e.Left), "left side")
		part(e.Right, e.Left.Type(), "right side")
	default:
		v.fail(e, "unknown expression %T", expr)
	}
}

// hasCtors requires that the values of a type are made with constructors. Only derived impls ask
// which one it is.
func (v *verifier) hasCtors(at Expr, ty types.Type) {
	if !v.InDerived {
		v.fail(at, "only a derived impl asks for the constructor of a value")
	}
	if err := v.HasCtors(ty); err != nil {
		v.fail(at, "%v", err)
	}
}

// record returns the record type that a type is.
func (v *verifier) record(at Expr, ty types.Type) (*Type, []types.Type) {
	if con, ok := ty.(types.TCon); ok {
		if info := v.Type(con.Sym); info != nil && info.Record {
			return info, con.Args
		}
	}
	v.fail(at, "%s is no record", show(ty)[0])
	return nil, nil
}

func (v *verifier) field(at Expr, info *Type, args []types.Type, name string, want types.Type) {
	ty := info.Field(name, args)
	if ty == nil {
		v.fail(at, "%s has no field %s", info.Sym.Name, name)
		return
	}
	v.equal(at, "field "+name, ty, want)
}

// pattern checks that a pattern is for values of a type, and brings its variables
// into scope.
func (v *verifier) pattern(pat Pattern, ty types.Type, names *[]*symbol.Symbol) {
	if pat == nil || pat.Type() == nil {
		v.fail(pat, "a pattern without a type")
		return
	}
	defer v.place(pat)()
	v.equal(pat, "pattern", ty, pat.Type())
	is := func(ty types.Type) {
		v.equal(pat, strings.TrimPrefix(fmt.Sprintf("%T", pat), "*core."), ty, pat.Type())
	}
	con, _ := ty.(types.TCon)
	switch p := pat.(type) {
	case *PWild:
	case *PVar:
		v.bind(p, p.Sym)
		v.Locals[p.Sym] = types.Scheme{Ty: ty}
		*names = append(*names, p.Sym)
	case *PInt:
		is(types.TInt)
	case *PFloat:
		is(types.TFloat)
	case *PString:
		is(types.TString)
	case *PBool:
		is(types.TBool)
	case *PUnit:
		is(types.TUnit)
	case *PNil, *PCons:
		if con.Sym != symbol.List {
			v.fail(pat, "a pattern for lists and a value of type %s", show(ty)[0])
			return
		}
		if cons, ok := p.(*PCons); ok {
			v.pattern(cons.Head, con.Args[0], names)
			v.pattern(cons.Tail, ty, names)
		}
	case *PTuple:
		if con.Sym != symbol.Tuple || len(con.Args) != len(p.Items) {
			v.fail(pat, "a pattern for %d-tuples and a value of type %s", len(p.Items), show(ty)[0])
			return
		}
		for i, item := range p.Items {
			v.pattern(item, con.Args[i], names)
		}
	case *PCtor:
		info := v.Type(con.Sym)
		if info == nil || info.Record || len(info.Params) != len(con.Args) {
			v.fail(pat, "a pattern for a constructor and a value of type %s", show(ty)[0])
			return
		}
		i := slices.IndexFunc(info.Ctors, func(c *Ctor) bool { return c.Sym == p.Sym })
		if i < 0 || len(p.Args) != len(info.Ctors[i].Args) {
			v.fail(pat, "%s with %d arguments is no constructor of %s", p.Sym.Name, len(p.Args), show(ty)[0])
			return
		}
		for j, arg := range p.Args {
			v.pattern(arg, types.Substitute(info.Ctors[i].Args[j], info.Params, con.Args), names)
		}
	case *PRecord:
		for i, f := range p.Fields {
			if slices.ContainsFunc(p.Fields[:i], func(other PField) bool { return other.Name == f.Name }) {
				v.fail(p, "field %s is there twice", f.Name)
			}
		}
		info := v.Type(con.Sym)
		if info == nil || !info.Record {
			v.fail(pat, "a pattern for a record and a value of type %s", show(ty)[0])
			return
		}
		for _, f := range p.Fields {
			field := info.Field(f.Name, con.Args)
			if field == nil {
				v.fail(pat, "%s has no field %s", info.Sym.Name, f.Name)
				continue
			}
			v.pattern(f.Pat, field, names)
		}
	case *POr:
		if len(p.Alts) < 2 {
			v.fail(pat, "%d alternatives", len(p.Alts))
		}
		var first []*symbol.Symbol
		has := map[*symbol.Symbol]types.Type{}
		for i, alt := range p.Alts {
			if _, ok := alt.(*POr); ok {
				v.fail(alt, "alternatives in alternatives")
			}
			for _, s := range first { // it is the same variable in each
				delete(v.bound, s)
			}
			var own []*symbol.Symbol
			v.pattern(alt, ty, &own)
			if i == 0 {
				first = own
				for _, s := range own {
					has[s] = v.Locals[s].Ty
				}
				continue
			}
			for _, s := range own {
				if has[s] == nil {
					v.fail(alt, "%s is not in the first alternative", s.Name)
				} else {
					v.equal(alt, s.Name, has[s], v.Locals[s].Ty)
				}
			}
			if len(own) != len(first) {
				v.fail(alt, "an alternative with %d variables, and the first one has %d", len(own), len(first))
			}
		}
		*names = append(*names, first...)
	default:
		v.fail(pat, "unknown pattern %T", pat)
	}
}
