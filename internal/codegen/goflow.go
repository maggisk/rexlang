package codegen

import (
	"slices"

	"github.com/maggisk/rexlang/internal/ir"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// This file finds parameters, results and variables that only pass on what is in an any.
//
// A value that comes out of an any should go into the next one as the same any, because making a new one
// takes time (see gotypes.go). On the way it can be the argument or the result of a function, or the
// result of an if. In
//
//	longest xs best =
//	    match xs
//	        when [x|rest] ->
//	            longest rest (if x > best then x else best)
//	        when [] ->
//	            best
//
//	all = map (\names -> longest names "") groups
//
// everything that best gets comes out of a list or is a literal, and at the end it goes into a list. So best,
// the result of the if and that of longest are an any. Code that needs the String takes it out.
//
// What also gets something that was just worked out, such as a sum, has its real type. Otherwise each
// turn of a loop would put a number into an any. And if nothing goes into an any later, there is nothing to gain.
//
// Two things are worth an any of their own, because more than one use may need it:
//   - a field of a type that companion files do not know, if it is a text or a struct and some code puts it
//     into an any. Numbers are often worked out and compared, and less work to put into an any.
//   - a variable that goes into an any in several places, or in a function or loop further inside (isShared).

// goFlow is what is known about the parameters, results, variables and fields of a program.
type goFlow struct {
	*goTypes
	signature func(ir.Callee) goSignature // of externals and methods of dictionaries
	params    map[*symbol.Symbol][]*goPlace
	results   map[*symbol.Symbol]*goPlace
	variables map[*symbol.Symbol]*goPlace // also parameters, and what patterns bind
	fields    map[*goField]*goPlace
	places    []*goPlace
	depth     int // how many functions and loops are around the code
}

// goPlace is a parameter, a result, a variable or a field: something that gets values, and passes them on to
// others. Where it makes no difference whether a value is in an any, it is nil.
type goPlace struct {
	from, to []*goPlace
	fromAny  bool // it gets something that comes out of an any
	toAny    bool // what it gets goes into an any, maybe after some other places
	isOther  bool // it gets something else too, which is no literal
	// prefersAny says that a field is an any as soon as toAny is set, whatever it gets
	prefersAny bool
	// Only for a local definition, and a parameter that stays the same in all turns of a loop: where it is used,
	// and how many functions and loops are around it
	isDefined bool
	uses      []goUse
	depth     int
}

// goUse is a mention of a variable that goes to a place.
type goUse struct {
	to    *goPlace
	depth int
}

// isShared reports whether a variable with the real type should have an any too, for what needs one.
func (p *goPlace) isShared() bool {
	if p == nil || !p.isDefined || p.staysAny() {
		return false
	}
	uses := 0
	for _, u := range p.uses {
		if u.to == anyPlace || u.to.staysAny() {
			if uses++; uses > 1 || u.depth > p.depth {
				return true
			}
		}
	}
	return false
}

// anyPlace is everything that has the type any: what is in a list, and what a function for any type gets.
var anyPlace = &goPlace{}

// staysAny reports whether a place is an any although its type is known.
func (p *goPlace) staysAny() bool { return p != nil && p != anyPlace && p.toAny && !p.isOther }

// newGoFlow looks at all functions of a program.
func newGoFlow(prog *ir.Program, forms *goTypes, signature func(ir.Callee) goSignature) *goFlow {
	f := &goFlow{goTypes: forms, signature: signature, params: map[*symbol.Symbol][]*goPlace{}, results: map[*symbol.Symbol]*goPlace{}, variables: map[*symbol.Symbol]*goPlace{}, fields: map[*goField]*goPlace{}}
	for _, d := range prog.Decls {
		if d, ok := d.(ir.DFuncs); ok {
			f.declare(&d.FuncGroup, nil)
		}
	}
	for _, d := range prog.Decls {
		switch d := d.(type) {
		case ir.DFuncs:
			f.group(&d.FuncGroup)
		case ir.DConst:
			f.expr(d.Body, f.fixed(f.goType(d.Scheme.Ty)))
		case ir.DTest:
			f.expr(d.Body, nil)
		}
	}
	f.solve()
	for field, p := range f.fields {
		if p.staysAny() {
			field.ty = goAny
		}
	}
	return f
}

// solve finds out what the places get from each other.
func (f *goFlow) solve() {
	// spread goes on from some places to the next ones, as long as visit says that this is news
	spread := func(next func(*goPlace) []*goPlace, places []*goPlace, visit func(*goPlace) bool) {
		for len(places) > 0 {
			p := places[len(places)-1]
			places = places[:len(places)-1]
			for _, q := range next(p) {
				if visit(q) {
					places = append(places, q)
				}
			}
		}
	}
	having := func(has func(*goPlace) bool) []*goPlace {
		var found []*goPlace
		for _, p := range f.places {
			if has(p) {
				found = append(found, p)
			}
		}
		return found
	}
	to := func(p *goPlace) []*goPlace { return p.to }
	spread(func(p *goPlace) []*goPlace { return p.from }, having(func(p *goPlace) bool { return p.toAny }), func(p *goPlace) bool {
		isNew := !p.toAny
		p.toAny = true
		return isNew
	})
	for _, p := range f.fields {
		if p.prefersAny && p.toAny {
			p.fromAny, p.isOther = true, false
		}
	}
	for again := true; again; {
		spread(to, having(func(p *goPlace) bool { return p.isOther }), func(p *goPlace) bool {
			isNew := !p.isOther && !(p.prefersAny && p.toAny)
			p.isOther = p.isOther || isNew
			return isNew
		})
		reached := map[*goPlace]bool{}
		start := having(func(p *goPlace) bool { return p.fromAny && !p.isOther })
		for _, p := range start {
			reached[p] = true
		}
		spread(to, start, func(p *goPlace) bool {
			isNew := !p.isOther && !reached[p]
			reached[p] = reached[p] || isNew
			return isNew
		})
		// Those that only get literals have the real type, and so do those that get something from them
		again = false
		for _, p := range f.places {
			if !p.isOther && !reached[p] {
				p.isOther, again = true, true
			}
		}
	}
}

// place returns the place for something of a type.
func (f *goFlow) place(ty types.Type) *goPlace {
	if p := f.fixed(f.goType(ty)); p != nil || !f.isBoxed(f.goType(ty)) {
		return p
	}
	p := &goPlace{}
	f.places = append(f.places, p)
	return p
}

// fixed returns the place for something that always has the same Go type.
func (f *goFlow) fixed(ty string) *goPlace {
	if ty == goAny {
		return anyPlace
	}
	return nil
}

// flows notes that the values of a place go to another one.
func flows(from, to *goPlace) {
	switch {
	case from == nil || to == nil || from == anyPlace && to == anyPlace:
	case from == anyPlace:
		to.fromAny = true
	case to == anyPlace:
		from.toAny = true
	default:
		from.to, to.from = append(from.to, to), append(to.from, from)
	}
}

// getsOther notes that a place gets something that is in no any yet.
func (p *goPlace) getsOther() {
	if p != nil && p != anyPlace {
		p.isOther = true
	}
}

// declare makes the places of functions. If they are joined, they have the result of the function
// around them.
func (f *goFlow) declare(group *ir.FuncGroup, around *goPlace) {
	for _, fn := range group.Funcs {
		ty := fn.Scheme.Ty
		params := make([]*goPlace, len(fn.Params))
		for i, p := range fn.Params {
			_, ty, _ = types.SplitFun(ty)
			params[i] = f.place(p.Ty)
			f.variables[p.Sym] = params[i]
			if group.Loop && p.Fixed {
				params[i].isDefinedAt(f.depth)
			}
		}
		f.params[fn.Sym] = params
		if f.results[fn.Sym] = around; !group.Joined {
			f.results[fn.Sym] = f.place(ty)
		}
		if fn.Impl == nil {
			continue
		}
		// The dictionary of the impl calls it, with the types that the trait says
		method := f.signature(ir.Callee{Sym: fn.Method})
		for i, p := range params {
			if i >= len(method.params) || method.params[i] == goAny {
				flows(anyPlace, p)
			} else {
				p.getsOther()
			}
		}
		if len(params) > len(method.params) || method.result == goAny {
			flows(f.results[fn.Sym], anyPlace)
		}
	}
}

func (f *goFlow) group(group *ir.FuncGroup) {
	if group.Loop || !group.Joined {
		f.depth++
		defer func() { f.depth-- }()
	}
	for _, fn := range group.Funcs {
		f.expr(fn.Body, f.results[fn.Sym])
	}
}

// isDefinedAt notes that a place is a variable which can have an any of its own.
func (p *goPlace) isDefinedAt(depth int) {
	if p != nil && p != anyPlace {
		p.isDefined, p.depth = true, depth
	}
}

// field returns the place for a field.
func (f *goFlow) field(of *goField) *goPlace {
	if !f.isBoxed(of.ty) {
		return f.fixed(of.ty)
	}
	if f.fields[of] == nil {
		p := &goPlace{prefersAny: of.ty == "string" || f.isStruct(of.ty)}
		f.fields[of] = p
		f.places = append(f.places, p)
	}
	return f.fields[of]
}

// isWritten reports whether an atom stands in the source as it is.
func isWritten(a ir.Atom) bool {
	switch a := a.(type) {
	case ir.AVar:
		return a.Sym.Kind == symbol.Constructor
	case ir.AFunc:
		return false
	}
	return true
}

// atom notes that a place gets an atom. A literal is as good as a value that is in an any: Go can have it
// there when the program starts.
func (f *goFlow) atom(a ir.Atom, to *goPlace) {
	switch a := a.(type) {
	case ir.AVar:
		if from, known := f.variables[a.Sym]; known {
			flows(from, to)
			if from != nil && from.isDefined && to != nil {
				from.uses = append(from.uses, goUse{to, f.depth})
			}
		} else if a.Sym.Kind != symbol.Constructor {
			to.getsOther()
		}
	case ir.AFunc:
		f.call(a.Callee, nil)
	}
}

func (f *goFlow) atoms(atoms []ir.Atom, to *goPlace) {
	for _, a := range atoms {
		f.atom(a, to)
	}
}

// call notes what a function gets. If arguments are missing, it is a function value.
func (f *goFlow) call(c ir.Callee, args []ir.Atom) {
	params, known := f.params[c.Sym]
	switch {
	case known:
	case c.Sym.Kind == symbol.Constructor:
		fields := f.ctors[c.Sym].fields
		for i := range fields {
			params = append(params, f.field(&fields[i]))
		}
	default:
		for _, ty := range f.signature(c).params {
			params = append(params, f.fixed(ty))
		}
	}
	for i, p := range params {
		if i < len(args) {
			f.atom(args[i], p)
		} else {
			flows(anyPlace, p)
		}
	}
	if len(args) < len(params) {
		flows(f.results[c.Sym], anyPlace)
	}
}

func (f *goFlow) expr(expr ir.Expr, to *goPlace) {
	switch e := expr.(type) {
	case ir.EAtom:
		f.atom(e.A, to)
	case ir.EComplex:
		f.cexpr(e.C, to)
	case ir.ELet:
		p := f.place(e.Scheme.Ty)
		p.isDefinedAt(f.depth)
		f.variables[e.Sym] = p
		f.cexpr(e.Bind, p)
		f.expr(e.Body, to)
	case ir.EFuncs:
		for _, group := range e.Groups {
			f.declare(group, to)
		}
		for _, group := range e.Groups {
			f.group(group)
		}
		f.expr(e.Body, to)
	case ir.ELetDict:
		f.expr(e.Body, to)
	case ir.EJump:
		f.call(e.Callee, e.Args)
		flows(f.results[e.Sym], to)
	}
}

func (f *goFlow) cexpr(c ir.CExpr, to *goPlace) {
	switch c := c.(type) {
	case ir.CAtom:
		f.atom(c.A, to)
	case ir.CCall:
		f.call(c.Callee, c.Args)
		if from, known := f.results[c.Sym]; known {
			flows(from, to)
		} else if c.Sym == symbol.Error || c.Sym == symbol.Todo { // it has no result
		} else if c.Sym.Kind != symbol.Constructor && f.signature(c.Callee).result == goAny {
			flows(anyPlace, to)
		} else {
			to.getsOther()
		}
	case ir.CPartial:
		f.call(c.Callee, c.Args)
	case ir.CApp:
		f.atom(c.Func, nil)
		f.atom(c.Arg, anyPlace)
		flows(anyPlace, to)
	case ir.CBinop:
		if c.Op == "Cons" {
			f.atom(c.Left, anyPlace)
		}
		to.getsOther()
	case ir.CIf:
		f.expr(c.Then, to)
		f.expr(c.Else, to)
	case ir.CMatch:
		f.atom(c.Scrutinee, nil)
		var value *goPlace
		if v, ok := c.Scrutinee.(ir.AVar); ok {
			value = f.variables[v.Sym]
		}
		for _, arm := range c.Arms {
			f.pattern(arm.Pat, value)
			f.expr(arm.Body, to)
		}
	case ir.CBlock:
		f.expr(c.Body, to)
	case ir.CLambda:
		for _, p := range c.Params {
			f.variables[p.Sym] = f.place(p.Ty)
			flows(anyPlace, f.variables[p.Sym])
		}
		f.depth++
		f.expr(c.Body, anyPlace)
		f.depth--
	case ir.CFieldAccess:
		f.fieldTo(f.of[c.Type].ctors[0].field(c.Field), to)
	case ir.CRecord:
		for _, field := range c.Fields {
			f.atom(field.Value, f.field(f.of[c.Type].ctors[0].field(field.Name)))
		}
		to.getsOther()
	case ir.CRecordUpdate:
		for _, u := range c.Updates {
			last := len(u.Path) - 1
			f.atom(u.Value, f.field(f.of[u.Types[last]].ctors[0].field(u.Path[last])))
		}
		to.getsOther()
	case ir.CList:
		f.atoms(c.Items, anyPlace)
	case ir.CTuple:
		f.atoms(c.Items, anyPlace)
		if slices.ContainsFunc(c.Items, func(a ir.Atom) bool { return !isWritten(a) }) {
			to.getsOther()
		}
	default:
		to.getsOther()
	}
}

// fieldTo notes that the value of a field goes to a place.
func (f *goFlow) fieldTo(field *goField, to *goPlace) { flows(f.field(field), to) }

// pattern makes the places of the variables in a pattern, for a value that comes from a place.
func (f *goFlow) pattern(pat ir.Pattern, value *goPlace) {
	field := func(of *goField, pat ir.Pattern) {
		if v, ok := pat.(ir.PVar); ok {
			f.variables[v.Sym] = f.place(v.Ty)
			f.fieldTo(of, f.variables[v.Sym])
		} else {
			f.pattern(pat, nil)
		}
	}
	switch p := pat.(type) {
	case ir.PVar: // the whole value
		if f.variables[p.Sym] = value; value == nil {
			f.variables[p.Sym] = f.place(p.Ty)
			f.variables[p.Sym].getsOther()
		}
	case ir.PCons:
		field(&goField{ty: goAny}, p.Head)
		field(&goField{ty: goList}, p.Tail)
	case ir.PTuple:
		for _, item := range p.Pats {
			field(&goField{ty: goAny}, item)
		}
	case ir.PCtor:
		for i, arg := range p.Args {
			field(&f.ctors[p.Sym].fields[i], arg)
		}
	case ir.PRecord:
		for _, pf := range p.Fields {
			field(f.of[p.Type].ctors[0].field(pf.Name), pf.Pat)
		}
	}
}
