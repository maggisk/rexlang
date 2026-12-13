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
// defined where they are used, and that evidence proves what it has to. It does for
// the IR what core.Verify does for the typed tree, and finds what went wrong between
// the two. It returns the first problem of each definition.
func Verify(p *Program) error {
	v := &verifier{Scope: core.NewScope(p.Tree), defined: map[*symbol.Symbol]bool{}, impls: map[*core.Impl]bool{}, bound: map[*symbol.Symbol]bool{}}
	v.Module = len(p.Tree.Modules) // the modules are one program now
	Definitions(p, func(s *symbol.Symbol, _ Expr) { v.defined[s] = true })
	for _, d := range p.Decls {
		switch d := d.(type) {
		case DExternal:
			v.defined[d.Sym] = true
		case DImpl:
			v.impls[d.Impl] = true
		case DType:
			for _, c := range d.Decl.Ctors {
				v.defined[c.Sym] = true
			}
		}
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
	for _, d := range p.Decls {
		switch d := d.(type) {
		case DLet:
			check(d.Sym.Qualified(), func() {
				v.general(d.Scheme, func() types.Type { return v.expr(d.Body) })
			})
		case DLetRec:
			for _, b := range d.Bindings {
				check(b.Sym.Qualified(), func() {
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
					if m.Sym != d.Impl.Methods[i].Sym {
						fail("%s stands where %s should be", m.Sym.Name, d.Impl.Methods[i].Sym.Name)
					}
					v.general(m.Scheme, func() types.Type { return v.expr(m.Body) })
				}
			})
		case DTest:
			check("test "+d.Name, func() { v.expr(d.Body) })
		}
	}
	if p.Main != nil {
		check("start", func() {
			v.same("main", types.TFun(types.TList(types.TString), types.TInt), v.atom(p.Start))
		})
	}
	return errors.Join(problems...)
}

// verifier stops at the first mistake in a definition, with a panic.
type verifier struct {
	*core.Scope
	defined map[*symbol.Symbol]bool // at top level of the program
	impls   map[*core.Impl]bool     // of the program
	bound   map[*symbol.Symbol]bool // local variables that had a value already
	inScope []*symbol.Symbol        // local variables that have one here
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
		if s.Kind != symbol.Local && s.Kind != symbol.Method && s.Kind != symbol.Builtin && !v.defined[s] {
			fail("%s is not part of the program", s.Qualified())
		}
		used, err := v.Use(scheme, args, evidence)
		v.must(err)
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
		for _, f := range c.Fields {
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
	info := v.Program.TypeOf(con.Sym)
	if info == nil || !info.Record || con.Sym != want {
		fail("%s is not the record type %s", types.TypeToString(ty), want.Name)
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
		info := v.Program.TypeOf(con.Sym)
		if info == nil {
			fail("a pattern for a constructor and a value of type %s", types.TypeToString(ty))
		}
		i := slices.IndexFunc(info.Ctors, func(c *core.Ctor) bool { return c.Sym == p.Sym })
		if i < 0 || len(info.Ctors[i].Args) != len(p.Args) {
			fail("%s is no constructor of %s", p.Sym.Name, info.Sym.Name)
		}
		for j, arg := range p.Args {
			v.pattern(arg, types.Substitute(info.Ctors[i].Args[j], info.Params, con.Args))
		}
	case PRecord:
		info, args := v.record(ty, p.Type)
		for _, f := range p.Fields {
			v.pattern(f.Pat, info.Field(f.Name, args))
		}
	default:
		fail("unknown pattern %T", pat)
	}
}
