package resolve

import (
	"fmt"
	"maps"
	"slices"
	"unicode"
	"unicode/utf8"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/symbol"
)

// report notes an error in what is being resolved, and what exactly is wrong there. The rest is resolved as well,
// to find all errors at once. A mistake that is made again in the same declaration is only noted once.
func (r *resolver) report(err error, line int, at diag.Span) {
	d := diag.Of(diag.At(err, line, at))
	if !r.noted[d.Msg] {
		if r.noted == nil {
			r.noted = map[string]bool{}
		}
		r.noted[d.Msg] = true
		r.errs = append(r.errs, d)
	}
}

// problems returns the errors that were noted, or nil.
func (r *resolver) problems() error { return diag.Together(r.errs) }

// bodies resolves the names inside of the declarations of the module. Tests come
// later.
func (r *resolver) bodies() {
	for i, t := range r.Types {
		r.noted = nil
		for j, c := range t.Ctors {
			t.Ctors[j].ArgTypes = r.types(c.ArgTypes)
		}
		fields := make([]ast.RecordFieldDef, len(t.RecordFields))
		for j, f := range t.RecordFields {
			f.Type = r.typ(f.Type)
			fields[j] = f
		}
		if t.RecordFields != nil {
			t.RecordFields = fields
		}
		if t.AliasType != nil {
			t.AliasType = r.typ(t.AliasType)
		}
		r.Types[i] = t
	}
	for _, t := range r.Traits {
		r.noted = nil
		for j, m := range t.Methods {
			t.Methods[j].Type = r.typ(m.Type)
		}
	}
	for i, e := range r.Externals {
		r.noted = nil
		r.Externals[i].Type = r.typ(e.Type)
	}
	impls := make([]ast.ImplDecl, len(r.Impls))
	for i, impl := range r.Impls {
		r.noted = nil
		impls[i] = r.impl(impl)
	}
	r.Impls = impls
	for _, d := range r.Definitions {
		r.noted = nil
		if d.Sym.Name != "_" && d.Pattern == "" {
			r.mention(d.Sym.At, d.Sym)
		}
		if d.Signature != nil {
			r.mention(d.Signature.NameAt, d.Sym)
			d.Signature.Type = r.typ(d.Signature.Type)
		}
		before := len(r.Mentions)
		d.Body = r.expr(d.Body)
		if taken, ok := d.Body.(ast.LetPat); ok {
			r.Mentions = append(r.Mentions[:before:before], mentionsInSplit(r.Mentions[before:], taken, d.Sym)...)
		}
	}
}

func (r *resolver) impl(impl ast.ImplDecl) ast.ImplDecl {
	var err error
	if impl.Trait, err = r.typeOrTrait(symbol.Trait, impl.TraitName, impl.Line); err != nil {
		r.report(err, impl.Line, impl.TraitAt)
	}
	r.mention(impl.TraitAt, impl.Trait)
	impl.TargetType = r.typ(impl.TargetType)
	methods := make([]ast.ImplMethod, len(impl.Methods))
	for i, m := range impl.Methods {
		m.Sym = r.methods[impl.Trait][m.Name]
		r.mention(m.NameAt, m.Sym)
		m.Body = r.expr(m.Body)
		methods[i] = m
	}
	impl.Methods = methods
	return impl
}

// tests resolves the tests of the module.
func (r *resolver) tests() {
	for _, t := range r.Tests {
		r.noted = nil
		r.test(t)
	}
}

func (r *resolver) test(t *Test) {
	outer := r.top
	defer func() { r.top, r.locals, r.testing = outer, scope{}, nil }()
	r.top.inTest, r.testing = true, t
	r.top.aliases = map[string]*Module{}
	for alias, m := range outer.aliases {
		r.top.aliases[alias] = m
	}
	// By this test, which can hide what the module imports, but not import two
	// things under one name
	imported, aliases := map[string]*symbol.Symbol{}, map[string]bool{}
	body := make([]ast.Expr, 0, len(t.Body))
	for _, expr := range t.Body {
		switch e := expr.(type) {
		case ast.Import:
			if e.Alias != "" && !aliases[e.Alias] {
				aliases[e.Alias] = true
				delete(r.top.aliases, e.Alias)
			}
			before := len(r.errs)
			m := r.importModule(e, func(s *symbol.Symbol, name string, line int) error {
				key := kindName(s.Kind) + " " + name
				if other := imported[key]; other != nil && other != s {
					return errorAt(line, "this test imports '%s' twice, from %s and from %s", name, other.Module, s.Module)
				}
				imported[key] = s
				r.bindImported(s, name)
				return nil
			})
			if len(r.errs) > before {
				return // a name is missing
			}
			t.Imports = appendNew(t.Imports, m)
		case ast.Let:
			if e.InExpr == nil {
				expr = r.let(e)
			} else {
				expr = r.expr(e)
			}
		case ast.LetRec:
			if e.InExpr == nil {
				expr = r.letRec(e)
			} else {
				expr = r.expr(e)
			}
		case ast.LetPat:
			if e.InExpr == nil {
				expr = r.letPat(e)
			} else {
				expr = r.expr(e)
			}
		default:
			expr = r.expr(e)
		}
		body = append(body, expr)
	}
	t.Body = body
	t.scope = r.top
}

// bindImported makes something that a test imports visible in the test. It hides
// what the module has under that name.
func (r *resolver) bindImported(s *symbol.Symbol, name string) {
	if s.Kind != symbol.Type && s.Kind != symbol.Trait && s.Kind != symbol.Constructor {
		r.locals.bind(name, s)
		return
	}
	names := r.top.names
	hidden := map[string]*symbol.Symbol{}
	for n, other := range names.of(s.Kind) {
		hidden[n] = other
	}
	hidden[name] = s
	switch s.Kind {
	case symbol.Type:
		names.types = hidden
	case symbol.Trait:
		names.traits = hidden
	default:
		names.values = hidden
	}
	r.top.names = names
}

// ---------------------------------------------------------------------------
// Expressions
// ---------------------------------------------------------------------------

func (r *resolver) exprs(exprs []ast.Expr) []ast.Expr {
	out := make([]ast.Expr, len(exprs))
	for i, e := range exprs {
		out[i] = r.expr(e)
	}
	return out
}

// expr returns an expression with the symbols of its names filled in. After an error, some are missing.
func (r *resolver) expr(expr ast.Expr) ast.Expr {
	report := func(err error) {
		if err != nil {
			r.report(err, ast.LineOf(expr), ast.PlaceOf(expr))
		}
	}
	var err error
	switch e := expr.(type) {
	case ast.IntLit, ast.FloatLit, ast.StringLit, ast.BoolLit, ast.UnitLit:
		return e

	case ast.Var:
		e.Sym, err = r.value(e.Name, e.Line)
		report(err)
		r.mention(e.At, e.Sym)
		return e
	case ast.DotAccess:
		name := e.ModuleName + "." + e.FieldName
		s, err := r.value(name, e.Line)
		report(err)
		r.mention(e.At, s)
		return ast.Var{Name: name, Line: e.Line, Sym: s, At: e.At}
	case ast.TypeMember:
		if e.Sym, err = r.typeOrTrait(symbol.Type, e.TypeName, e.Line); err != nil {
			d := diag.Of(err)
			d.Msg = fmt.Sprintf("in '%s:%s': %s", e.TypeName, e.Member, d.Msg)
			report(d)
			return e
		}
		r.mention(startOf(e.At, e.TypeName), e.Sym)
		if m := r.modules[r.Source.DecodeImport()]; m != nil && e.Decodes() {
			if r.testing != nil {
				r.testing.Imports = appendNew(r.testing.Imports, m)
			} else {
				r.Imports = appendNew(r.Imports, m)
			}
		}
		return e

	case ast.StringInterp:
		e.Parts = r.exprs(e.Parts)
		return e
	case ast.TaggedTemplate:
		e.Sym, err = r.value(e.Tag, e.Line)
		report(err)
		r.mention(startOf(e.At, e.Tag), e.Sym)
		e.Values = r.exprs(e.Values)
		return e

	case ast.UnaryMinus:
		e.Expr = r.expr(e.Expr)
		return e
	case ast.Binop:
		e.Left, e.Right = r.expr(e.Left), r.expr(e.Right)
		return e
	case ast.If:
		e.Cond, e.ThenExpr, e.ElseExpr = r.expr(e.Cond), r.expr(e.ThenExpr), r.expr(e.ElseExpr)
		return e
	case ast.App:
		e.Func, e.Arg = r.expr(e.Func), r.expr(e.Arg)
		return e
	case ast.ListLit:
		e.Items = r.exprs(e.Items)
		return e
	case ast.TupleLit:
		e.Items = r.exprs(e.Items)
		return e
	case ast.Assert:
		e.Expr = r.expr(e.Expr)
		return e

	case ast.Fun:
		mark := r.locals.mark()
		if e.Pat == nil {
			e.Sym = r.bind(e.Param, e.ParamAt)
		} else {
			e.Sym = symbol.NewLocal("argument", diag.Span{}) // no name in the source, and nothing can mention it
			e.Pat = r.pattern(e.Pat, int(e.ParamAt.Line))
		}
		e.Body = r.expr(e.Body)
		r.locals.reset(mark)
		return e

	case ast.Match:
		e.Scrutinee = r.expr(e.Scrutinee)
		arms := make([]ast.MatchArm, len(e.Arms))
		for i, arm := range e.Arms {
			mark := r.locals.mark()
			arm.Pat = r.pattern(arm.Pat, arm.Line)
			arm.Body = r.expr(arm.Body)
			r.locals.reset(mark)
			arms[i] = arm
		}
		e.Arms = arms
		return e

	case ast.Let, ast.LetRec, ast.LetPat, ast.Do, ast.Bind:
		mark := r.locals.mark()
		resolved, ok := r.localDefinition(e)
		r.locals.reset(mark)
		if !ok {
			report(errorAt(0, "this let has no 'in': write 'in', and then what the let gives"))
		}
		return resolved

	case ast.RecordCreate:
		e.Sym, err = r.constructor(e.TypeName, e.Line, unknownRecord)
		report(err)
		r.mention(startOf(e.At, e.TypeName), e.Sym)
		fields := make([]ast.RecordFieldExpr, len(e.Fields))
		for i, f := range e.Fields {
			fields[i] = ast.RecordFieldExpr{Name: f.Name, Value: r.expr(f.Value), At: f.At}
		}
		e.Fields = fields
		return e
	case ast.FieldAccess:
		e.Record = r.expr(e.Record)
		return e
	case ast.RecordUpdate:
		e.Record = r.expr(e.Record)
		updates := make([]ast.RecordFieldUpdate, len(e.Updates))
		for i, u := range e.Updates {
			updates[i] = ast.RecordFieldUpdate{Path: u.Path, Value: r.expr(u.Value), At: u.At}
		}
		e.Updates = updates
		return e

	case ast.TypeDecl, ast.Import, ast.Export, ast.TraitDecl, ast.ImplDecl, ast.TypeAnnotation, ast.ExternalDecl, ast.PlatformDecl, ast.TestDecl:
		report(errorAt(0, "this declaration can only stand at the top level of a module"))
		return expr
	}
	report(errorAt(0, "unknown expression %T", expr))
	return expr
}

// bind makes a new local name visible.
func (r *resolver) bind(name string, at diag.Span) *symbol.Symbol {
	s := symbol.NewLocal(name, at)
	r.locals.bind(name, s)
	if name != "_" {
		r.mention(at, s)
	}
	return s
}

// localDefinition resolves a let with what comes after its in. It reports whether there is an in.
func (r *resolver) localDefinition(expr ast.Expr) (ast.Expr, bool) {
	switch e := expr.(type) {
	case ast.Let:
		if e.InExpr == nil {
			return e, false
		}
		e = r.let(e)
		e.InExpr = r.expr(e.InExpr)
		return e, true
	case ast.LetRec:
		if e.InExpr == nil {
			return e, false
		}
		e = r.letRec(e)
		e.InExpr = r.expr(e.InExpr)
		return e, true
	case ast.LetPat:
		if e.InExpr == nil {
			return e, false
		}
		e = r.letPat(e)
		e.InExpr = r.expr(e.InExpr)
		return e, true
	case ast.Do:
		if e.InExpr == nil {
			return e, false
		}
		e.Body = r.expr(e.Body)
		e.InExpr = r.expr(e.InExpr)
		return e, true
	case ast.Bind:
		if e.InExpr == nil {
			return e, false
		}
		e.Body = r.expr(e.Body)
		e.Pat = r.pattern(e.Pat, e.Line)
		e.InExpr = r.expr(e.InExpr)
		return e, true
	}
	return expr, true
}

// let, letRec and letPat resolve a local definition and make its names visible.

func (r *resolver) let(e ast.Let) ast.Let {
	e.Signature = r.signature(e.Signature)
	if e.Recursive {
		e.Sym = r.bind(e.Name, e.NameAt)
	}
	e.Body = r.expr(e.Body)
	if !e.Recursive {
		e.Sym = r.bind(e.Name, e.NameAt)
	}
	if e.Signature != nil {
		r.mention(e.Signature.NameAt, e.Sym)
	}
	return e
}

// signature resolves the types that the signature of a local definition names. There can be none.
func (r *resolver) signature(s *ast.TypeAnnotation) *ast.TypeAnnotation {
	if s == nil {
		return nil
	}
	resolved := *s // tests and other modules can share the syntax tree
	resolved.Type = r.typ(s.Type)
	return &resolved
}

func (r *resolver) letRec(e ast.LetRec) ast.LetRec {
	bindings := make([]ast.LetRecBinding, len(e.Bindings))
	names := map[string]bool{}
	for i, b := range e.Bindings {
		if names[b.Name] && b.Name != "_" {
			r.report(errorAt(b.Line, "this let rec defines '%s' twice", b.Name), b.Line, b.NameAt)
		}
		names[b.Name] = true
		b.Sym = r.bind(b.Name, b.NameAt)
		bindings[i] = b
	}
	for i, b := range bindings {
		if b.Signature != nil {
			r.mention(b.Signature.NameAt, b.Sym)
		}
		bindings[i].Signature = r.signature(b.Signature)
		bindings[i].Body = r.expr(b.Body)
	}
	e.Bindings = bindings
	return e
}

func (r *resolver) letPat(e ast.LetPat) ast.LetPat {
	e.Body = r.expr(e.Body)
	e.Pat = r.pattern(e.Pat, e.Line)
	return e
}

// ---------------------------------------------------------------------------
// Patterns
// ---------------------------------------------------------------------------

// pattern resolves a pattern and makes its variables visible. It belongs to something at a line.
func (r *resolver) pattern(pat ast.Pattern, line int) ast.Pattern {
	names := map[string]bool{}             // of the alternative that this is in, and around it
	symbols := map[string]*symbol.Symbol{} // of the alternatives before it
	var resolve func(pat ast.Pattern) ast.Pattern
	all := func(pats []ast.Pattern) []ast.Pattern {
		out := make([]ast.Pattern, len(pats))
		for i, p := range pats {
			out[i] = resolve(p)
		}
		return out
	}
	constructor := func(name string, at diag.Span, what string) *symbol.Symbol {
		if at.Line > 0 {
			line = int(at.Line)
		}
		s, err := r.constructor(name, line, what)
		if err != nil {
			r.report(err, line, at)
		}
		r.mention(startOf(at, name), s)
		return s
	}
	resolve = func(pat ast.Pattern) ast.Pattern {
		switch p := pat.(type) {
		case ast.PVar:
			if names[p.Name] {
				r.report(errorAt(0, "the pattern uses the name '%s' twice. Give the parts different names and compare them afterwards", p.Name), int(p.At.Line), p.At)
			}
			names[p.Name] = true
			if p.Sym = symbols[p.Name]; p.Sym == nil {
				p.Sym = r.bind(p.Name, p.At)
				symbols[p.Name] = p.Sym
			} else {
				r.mention(p.At, p.Sym)
			}
			return p
		case ast.POr:
			before, all := names, make([]map[string]bool, len(p.Alts))
			alts := make([]ast.Pattern, len(p.Alts))
			for i, alt := range p.Alts {
				names = maps.Clone(before)
				alts[i], all[i] = resolve(alt), names
			}
			names = r.sameVariables(p.Alts, all)
			p.Alts = alts
			return p
		case ast.PCons:
			p.Head = resolve(p.Head)
			p.Tail = resolve(p.Tail)
			return p
		case ast.PTuple:
			p.Pats = all(p.Pats)
			return p
		case ast.PCtor:
			p.Sym = constructor(p.Name, p.At, unknownConstructor)
			p.Args = all(p.Args)
			return p
		case ast.PRecord:
			p.Sym = constructor(p.TypeName, p.At, unknownRecord)
			fields := make([]ast.PRecordField, len(p.Fields))
			for i, f := range p.Fields {
				fields[i] = ast.PRecordField{Name: f.Name, Pat: resolve(f.Pat), At: f.At}
			}
			p.Fields = fields
			return p
		}
		return pat
	}
	return resolve(pat)
}

// sameVariables requires that alternatives have the same variables, and returns those of all. names has what each one
// has, with those around it.
func (r *resolver) sameVariables(alts []ast.Pattern, names []map[string]bool) map[string]bool {
	every := map[string]bool{}
	for _, of := range names {
		maps.Copy(every, of)
	}
	for _, name := range slices.Sorted(maps.Keys(every)) {
		if i := slices.IndexFunc(names, func(of map[string]bool) bool { return !of[name] }); i >= 0 {
			at := ast.PatternPlace(alts[i])
			r.report(errorAt(0, "'%s' is not in the alternative %s. All alternatives need the same variables, because the arm can use them",
				name, ast.PatternText(alts[i])), int(at.Line), at)
			break
		}
	}
	return every
}

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

// lowercaseTypes are other names for built-in types.
var lowercaseTypes = map[string]*symbol.Symbol{
	"int": symbol.Int, "float": symbol.Float, "string": symbol.String, "bool": symbol.Bool,
}

// isTypeVariable reports whether a name in a type is a variable.
func isTypeVariable(name string) bool {
	first, _ := utf8.DecodeRuneInString(name)
	return !unicode.IsUpper(first)
}

func (r *resolver) types(syntax []ast.TySyntax) []ast.TySyntax {
	out := make([]ast.TySyntax, len(syntax))
	for i, s := range syntax {
		out[i] = r.typ(s)
	}
	return out
}

// typ returns the syntax of a type with the symbols of its names filled in. After an error, some are missing.
func (r *resolver) typ(syntax ast.TySyntax) ast.TySyntax {
	find := func(kind symbol.Kind, name string, at diag.Span) *symbol.Symbol {
		s, err := r.typeOrTrait(kind, name, int(at.Line))
		if err != nil {
			r.report(err, int(at.Line), at)
		}
		r.mention(startOf(at, name), s)
		return s
	}
	switch t := syntax.(type) {
	case ast.TyName:
		if s := lowercaseTypes[t.Name]; s != nil {
			t.Sym = s
			r.mention(t.At, s)
		} else if !isTypeVariable(t.Name) {
			t.Sym = find(symbol.Type, t.Name, t.At)
		}
		return t
	case ast.TyApp:
		t.Sym = find(symbol.Type, t.Name, t.At)
		t.Args = r.types(t.Args)
		return t
	case ast.TyFun:
		t.Arg = r.typ(t.Arg)
		t.Ret = r.typ(t.Ret)
		return t
	case ast.TyList:
		t.Elem = r.typ(t.Elem)
		return t
	case ast.TyTuple:
		t.Elems = r.types(t.Elems)
		return t
	case ast.TyConstrained:
		constraints := make([]ast.TyConstraint, len(t.Constraints))
		for i, c := range t.Constraints {
			c.Sym = find(symbol.Trait, c.Trait, c.At)
			constraints[i] = c
		}
		t.Constraints = constraints
		t.Inner = r.typ(t.Inner)
		return t
	}
	return syntax // () and records, about which the checker complains
}
