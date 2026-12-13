package ir

import (
	"errors"
	"fmt"
	"slices"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// Verify checks that a program makes sense: that types fit together, that names are
// defined where they are used, that evidence proves what it has to and only refers to
// impls of the program, and that every definition has the type that it has in the typed
// tree and comes after those that it mentions. It does for the IR what core.Verify does
// for the typed tree, and finds what went wrong between the two. It returns the first
// problem of each definition.
//
// It does not compare what definitions do. The conformance suite finds it if they do
// something else, or in another order.
func Verify(p *Program) error {
	v := &verifier{
		Scope:    core.NewScope(p.Tree),
		defined:  map[*symbol.Symbol]int{},
		types:    map[*symbol.Symbol]bool{},
		impls:    map[*core.Impl]bool{},
		evidence: map[*core.ByImpl]bool{},
		bindings: map[*symbol.Symbol]*core.Binding{},
		bound:    map[*symbol.Symbol]bool{},
	}
	v.Module = len(p.Tree.Modules) // the modules are one program now
	for _, m := range p.Tree.Modules {
		local := func(e core.Expr) bool {
			if let, ok := e.(*core.Let); ok {
				v.binds(let.Group)
			}
			return true
		}
		for _, step := range m.Steps {
			if step.Group != nil {
				v.binds(step.Group)
			}
		}
		m.Each(func(body core.Expr) { core.Walk(body, local) })
	}
	var problems []error
	check := func(name string, what func()) {
		defer func() {
			if r := recover(); r != nil {
				problem, ok := r.(mistake)
				if !ok {
					problem = mistake{fmt.Errorf("%v", r)}
				}
				problems = append(problems, fmt.Errorf("IR of %s: %w", name, problem.error))
			}
		}()
		what()
	}
	for i, d := range p.Decls {
		define := func(s *symbol.Symbol) {
			check(s.Qualified(), func() {
				if _, twice := v.defined[s]; twice {
					fail("it is defined twice")
				}
				v.defined[s] = i
			})
		}
		switch d := d.(type) {
		case DLet:
			if d.Sym.Name != "_" {
				define(d.Sym)
			}
		case DLetRec:
			for _, b := range d.Bindings {
				define(b.Sym)
			}
		case DExternal:
			define(d.Sym)
		case DType:
			v.types[d.Sym] = true
			for _, c := range d.Decl.Ctors {
				define(c.Sym)
			}
		case DImpl:
			if v.impls[d.Impl] {
				check(fmt.Sprintf("impl %s %s", d.Trait.Name, d.Target), func() { fail("it is there twice") })
			}
			v.impls[d.Impl] = true
		}
	}
	for i, d := range p.Decls {
		v.at = i
		switch d := d.(type) {
		case DLet:
			check(d.Sym.Qualified(), func() {
				_, isFunction := d.Body.(EComplex)
				if isFunction {
					_, isFunction = d.Body.(EComplex).C.(CLambda)
				}
				v.definition(d.Sym, d.Scheme, d.PerUse, isFunction, true)
				v.general(d.Scheme, func() types.Type { return v.expr(d.Body) })
			})
		case DLetRec:
			for _, b := range d.Bindings {
				check(b.Sym.Qualified(), func() {
					v.definition(b.Sym, b.Scheme, false, true, true)
					v.general(b.Scheme, func() types.Type { return v.cexpr(b.Bind) })
				})
			}
		case DImpl:
			check(fmt.Sprintf("impl %s %s", d.Trait.Name, d.Target), func() {
				v.must(v.Own(d.Impl.Scheme.Params))
				defer v.Enter(d.Impl.Scheme.Params, d.Impl.Scheme.Constraints)()
				if d.Trait != d.Impl.Trait || d.Target != d.Impl.Target || len(d.Methods) != len(d.Impl.Methods) {
					fail("it is not what evidence refers to")
				}
				for i, m := range d.Methods {
					v.like(d.Impl.Methods[i], m.Sym, m.Scheme, m.PerUse)
					v.general(m.Scheme, func() types.Type { return v.expr(m.Body) })
				}
			})
		case DTest:
			check("test "+d.Name, func() { v.expr(d.Body) })
		}
	}
	if p.Main != p.Start.Sym {
		problems = append(problems, errors.New("the program starts with something else than its main"))
	}
	if p.Main != nil {
		v.at = len(p.Decls)
		check("start", func() {
			v.same("main", types.TFun(types.TList(types.TString), types.TInt), v.atom(p.Start))
		})
	}
	return errors.Join(problems...)
}

// verifier stops at the first mistake in a definition, with a panic.
type verifier struct {
	*core.Scope
	at       int                              // the number of the declaration
	defined  map[*symbol.Symbol]int           // at top level of the program, by the number of the declaration
	types    map[*symbol.Symbol]bool          // of the program
	impls    map[*core.Impl]bool              // of the program
	evidence map[*core.ByImpl]bool            // that only refers to those
	bindings map[*symbol.Symbol]*core.Binding // all that the typed tree has, also local ones
	bound    map[*symbol.Symbol]bool          // local variables that had a value already
	inScope  []*symbol.Symbol                 // local variables that have one here
}

func (v *verifier) binds(g *core.Group) {
	for _, b := range g.Bindings {
		v.bindings[b.Sym] = b
	}
}

type mistake struct{ error }

func fail(format string, args ...any) { panic(mistake{fmt.Errorf(format, args...)}) }

func (v *verifier) must(err error) {
	if err != nil {
		panic(mistake{err})
	}
}

func (v *verifier) same(what string, want, got types.Type) {
	if got == nil {
		fail("%s has no type", what)
	}
	if !core.Equal(want, got) {
		s := types.Printer{}.Types(want, got)
		fail("%s should be %s, but is %s", what, s[0], s[1])
	}
}

// like requires that a definition has the name and the type of one in the typed tree.
func (v *verifier) like(b *core.Binding, s *symbol.Symbol, scheme types.Scheme, perUse bool) {
	if s != b.Sym {
		fail("%s stands where %s should be", s.Name, b.Sym.Name)
	}
	if !slices.Equal(scheme.Params, b.Scheme.Params) || !slices.Equal(scheme.Constraints, b.Scheme.Constraints) || !core.Equal(scheme.Ty, b.Scheme.Ty) {
		fail("the type of %s, or the order of its type parameters and constraints, is not that of the typed tree", s.Name)
	}
	if perUse != b.PerUse {
		fail("PerUse of %s is %v, and in the typed tree %v", s.Name, perUse, b.PerUse)
	}
}

// definition does that for a definition. The lowering can add local ones, for values
// that have no name in the source.
func (v *verifier) definition(s *symbol.Symbol, scheme types.Scheme, perUse, isFunction, top bool) {
	if b := v.bindings[s]; b != nil {
		v.like(b, s, scheme, perUse)
	} else if top {
		fail("the typed tree has no %s", s.Name)
	} else if len(scheme.Constraints) > 0 || perUse {
		fail("%s needs evidence, but nothing in the typed tree says which", s.Name)
	}
	if perUse && isFunction {
		fail("%s is a function, so nothing is worked out for each use", s.Name)
	}
}

// proofs requires that the program has all impls that evidence refers to.
func (v *verifier) proofs(evidence []core.Evidence) {
	for _, e := range evidence {
		if by, ok := e.(*core.ByImpl); ok && !v.evidence[by] {
			if !v.impls[by.Impl] {
				fail("the program has no impl %s %s, which evidence refers to", by.Impl.Trait.Name, by.Impl.Target)
			}
			v.evidence[by] = true
			v.proofs(by.Needs)
		}
	}
}

// general checks a definition. body returns the type of its value.
func (v *verifier) general(s types.Scheme, body func() types.Type) {
	v.must(v.Own(s.Params))
	leave := v.Enter(s.Params, s.Constraints)
	defer leave()
	v.must(v.Valid(s.Ty))
	v.same("the definition", s.Ty, body())
}

// bind gives a variable its type.
func (v *verifier) bind(s *symbol.Symbol, scheme types.Scheme) {
	if v.bound[s] {
		fail("%s is bound twice", s.Name)
	}
	v.bound[s] = true
	v.Locals[s] = scheme
	v.inScope = append(v.inScope, s)
}

// scope returns a function that ends the scope of what is bound until then.
func (v *verifier) scope() (leave func()) {
	mark := len(v.inScope)
	return func() {
		for _, s := range v.inScope[mark:] {
			delete(v.Locals, s)
		}
		v.inScope = v.inScope[:mark]
	}
}

func (v *verifier) atom(a Atom) types.Type {
	mention := func(s *symbol.Symbol, ty types.Type, args []types.Type, evidence []core.Evidence) {
		scheme, err := v.Lookup(s)
		v.must(err)
		if s.Kind != symbol.Local && s.Kind != symbol.Method && s.Kind != symbol.Builtin {
			if at, ok := v.defined[s]; !ok {
				fail("%s is not part of the program", s.Qualified())
			} else if at > v.at {
				fail("%s comes later", s.Qualified())
			}
		}
		used, err := v.Use(scheme, args, evidence)
		v.must(err)
		v.proofs(evidence)
		v.same(s.Name, used, ty)
	}
	switch a := a.(type) {
	case AVar:
		mention(a.Sym, a.Ty, a.Types, a.Evidence)
	case AImplRef:
		mention(a.Method, a.Ty, a.Types, a.Evidence)
		if by, ok := a.Evidence[0].(*core.ByImpl); !ok || by.Impl.Target != a.Target || !v.impls[by.Impl] {
			fail("%s refers to the impl for %s, but the evidence does not", a.Method.Name, a.Target)
		}
	case nil:
		fail("an atom is missing")
	}
	return TypeOf(a)
}

// expr returns the type of an expression.
func (v *verifier) expr(expr Expr) types.Type {
	defer v.scope()()
	switch e := expr.(type) {
	case EAtom:
		return v.atom(e.A)
	case EComplex:
		return v.cexpr(e.C)
	case ELet:
		_, isFunction := e.Bind.(CLambda)
		v.definition(e.Sym, e.Scheme, e.PerUse, isFunction, false)
		v.general(e.Scheme, func() types.Type { return v.cexpr(e.Bind) })
		v.bind(e.Sym, e.Scheme)
		return v.expr(e.Body)
	case ELetRec:
		for _, b := range e.Bindings {
			v.bind(b.Sym, b.Scheme)
		}
		for _, b := range e.Bindings {
			if _, ok := b.Bind.(CLambda); !ok {
				fail("%s uses itself, but is no function", b.Sym.Name)
			}
			v.definition(b.Sym, b.Scheme, false, true, false)
			v.general(b.Scheme, func() types.Type { return v.cexpr(b.Bind) })
		}
		return v.expr(e.Body)
	}
	fail("unknown expression %T", expr)
	return nil
}

func (v *verifier) cexpr(c CExpr) types.Type {
	number := func(evidence core.Evidence, ty types.Type) { v.must(v.Proves(evidence, symbol.Num, ty)) }
	switch c := c.(type) {
	case CAtom:
		return v.atom(c.A)
	case CBlock:
		return v.expr(c.Body)
	case CApp:
		v.same("the function", types.TFun(v.atom(c.Arg), c.Ty), v.atom(c.Func))
		return c.Ty
	case CBinop:
		left, right := v.atom(c.Left), v.atom(c.Right)
		switch c.Op {
		case "Add", "Sub", "Mul", "Div":
			number(c.Number, left)
			v.same("the result of "+c.Op, left, c.Ty)
		case "Mod":
			v.same("the left side of %", types.TInt, left)
			v.same("the result of %", types.TInt, c.Ty)
		case "Concat":
			v.same("the left side of ++", types.TString, left)
			v.same("the result of ++", types.TString, c.Ty)
		case "Cons":
			v.same("the list", types.TList(left), right)
			v.same("the result of ::", right, c.Ty)
			return c.Ty
		case "Eq", "Neq", "Lt", "Gt", "Leq", "Geq":
			v.same("the result of "+c.Op, types.TBool, c.Ty)
		default:
			fail("unknown operator %s", c.Op)
		}
		v.same("the right side of "+c.Op, left, right)
		return c.Ty
	case CUnaryMinus:
		number(c.Number, c.Ty)
		v.same("the operand of -", c.Ty, v.atom(c.Expr))
		return c.Ty
	case CIf:
		v.same("the condition", types.TBool, v.atom(c.Cond))
		v.same("then", c.Ty, v.expr(c.Then))
		v.same("else", c.Ty, v.expr(c.Else))
		return c.Ty
	case CMatch:
		scrutinee := v.atom(c.Scrutinee)
		if len(c.Arms) == 0 {
			fail("a match without arms")
		}
		for _, arm := range c.Arms {
			leave := v.scope()
			v.pattern(arm.Pat, scrutinee)
			v.same("an arm", c.Ty, v.expr(arm.Body))
			leave()
		}
		return c.Ty
	case CLambda:
		param, result, ok := types.SplitFun(c.Ty)
		if !ok {
			fail("the type of a lambda is %s", types.TypeToString(c.Ty))
		}
		v.must(v.Valid(c.Ty))
		defer v.scope()()
		v.bind(c.Param, types.Scheme{Ty: param})
		v.same("the result of a lambda", result, v.expr(c.Body))
		return c.Ty
	case CRecord:
		info, args := v.record(c.Ty, c.Type)
		if len(c.Fields) != len(info.Ctors[0].Fields) {
			fail("%d fields for %s", len(c.Fields), info.Sym.Name)
		}
		for i, f := range c.Fields {
			if slices.ContainsFunc(c.Fields[:i], func(other FieldInit) bool { return other.Name == f.Name }) {
				fail("field %s is there twice", f.Name)
			}
			v.same("field "+f.Name, info.Field(f.Name, args), v.atom(f.Value))
		}
		return c.Ty
	case CFieldAccess:
		info, args := v.record(v.atom(c.Record), c.Type)
		v.same("field "+c.Field, info.Field(c.Field, args), c.Ty)
		return c.Ty
	case CRecordUpdate:
		v.same("the record", c.Ty, v.atom(c.Record))
		for _, u := range c.Updates {
			at := c.Ty
			for i, field := range u.Path {
				info, args := v.record(at, u.Types[i])
				at = info.Field(field, args)
			}
			v.same("field "+u.Path[len(u.Path)-1], at, v.atom(u.Value))
		}
		return c.Ty
	case CList:
		for _, item := range c.Items {
			v.same("the list", c.Ty, types.TList(v.atom(item)))
		}
		if con, ok := c.Ty.(types.TCon); !ok || con.Sym != symbol.List {
			fail("the type of a list is %s", types.TypeToString(c.Ty))
		}
		v.must(v.Valid(c.Ty))
		return c.Ty
	case CTuple:
		items := make([]types.Type, len(c.Items))
		for i, item := range c.Items {
			items[i] = v.atom(item)
		}
		v.same("the tuple", types.TTuple(items), c.Ty)
		return c.Ty
	case CStringInterp:
		for _, part := range c.Parts {
			v.atom(part)
		}
		return types.TString
	case CAssert:
		v.same("the assertion", types.TBool, v.atom(c.Expr))
		return types.TUnit
	}
	fail("unknown expression %T", c)
	return nil
}

// record returns the record type that a type is, which has to be a certain one.
func (v *verifier) record(ty types.Type, want *symbol.Symbol) (*core.Type, []types.Type) {
	con, _ := ty.(types.TCon)
	info := v.Type(con.Sym)
	if info == nil || !info.Record || con.Sym != want || !v.types[want] {
		fail("%s is not the record type %s of the program", types.TypeToString(ty), want.Name)
	}
	return info, con.Args
}

// pattern checks a pattern for values of a type, and gives its variables theirs.
func (v *verifier) pattern(pat Pattern, ty types.Type) {
	con, _ := ty.(types.TCon)
	is := func(want types.Type) { v.same(fmt.Sprintf("the value for %T", pat), want, ty) }
	switch p := pat.(type) {
	case PWild:
	case PVar:
		v.same(p.Sym.Name, ty, p.Ty)
		v.bind(p.Sym, types.Scheme{Ty: ty})
	case PInt:
		is(types.TInt)
	case PFloat:
		is(types.TFloat)
	case PString:
		is(types.TString)
	case PBool:
		is(types.TBool)
	case PUnit:
		is(types.TUnit)
	case PNil, PCons:
		if con.Sym != symbol.List {
			fail("a pattern for lists and a value of type %s", types.TypeToString(ty))
		}
		if cons, ok := p.(PCons); ok {
			v.pattern(cons.Head, con.Args[0])
			v.pattern(cons.Tail, ty)
		}
	case PTuple:
		if con.Sym != symbol.Tuple || len(con.Args) != len(p.Pats) {
			fail("a pattern for %d-tuples and a value of type %s", len(p.Pats), types.TypeToString(ty))
		}
		for i, item := range p.Pats {
			v.pattern(item, con.Args[i])
		}
	case PCtor:
		info := v.Type(con.Sym)
		if info == nil {
			fail("a pattern for a constructor and a value of type %s", types.TypeToString(ty))
		}
		i := slices.IndexFunc(info.Ctors, func(c *core.Ctor) bool { return c.Sym == p.Sym })
		if i < 0 || len(info.Ctors[i].Args) != len(p.Args) || !v.types[info.Sym] {
			fail("%s is no constructor of %s", p.Sym.Name, info.Sym.Name)
		}
		for j, arg := range p.Args {
			v.pattern(arg, types.Substitute(info.Ctors[i].Args[j], info.Params, con.Args))
		}
	case PRecord:
		info, args := v.record(ty, p.Type)
		for i, f := range p.Fields {
			if slices.ContainsFunc(p.Fields[:i], func(other PRecordField) bool { return other.Name == f.Name }) {
				fail("field %s is there twice", f.Name)
			}
			v.pattern(f.Pat, info.Field(f.Name, args))
		}
	default:
		fail("unknown pattern %T", pat)
	}
}
