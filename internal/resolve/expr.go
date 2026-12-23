package resolve

import (
	"fmt"
	"unicode"
	"unicode/utf8"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/symbol"
)

// bodies resolves the names inside of the declarations of the module. Tests come
// later.
func (r *resolver) bodies() error {
	var err error
	for i, t := range r.Types {
		for j, c := range t.Ctors {
			if t.Ctors[j].ArgTypes, err = r.types(c.ArgTypes, t.Line); err != nil {
				return err
			}
		}
		fields := make([]ast.RecordFieldDef, len(t.RecordFields))
		for j, f := range t.RecordFields {
			if f.Type, err = r.typ(f.Type, t.Line); err != nil {
				return err
			}
			fields[j] = f
		}
		if t.RecordFields != nil {
			t.RecordFields = fields
		}
		if t.AliasType != nil {
			if t.AliasType, err = r.typ(t.AliasType, t.Line); err != nil {
				return err
			}
		}
		r.Types[i] = t
	}
	for _, t := range r.Traits {
		for j, m := range t.Methods {
			if t.Methods[j].Type, err = r.typ(m.Type, m.Line); err != nil {
				return err
			}
		}
	}
	for i, e := range r.Externals {
		if r.Externals[i].Type, err = r.typ(e.Type, e.Line); err != nil {
			return err
		}
	}
	impls := make([]ast.ImplDecl, len(r.Impls))
	for i, impl := range r.Impls {
		if impls[i], err = r.impl(impl); err != nil {
			return err
		}
	}
	r.Impls = impls
	for _, d := range r.Definitions {
		if d.Signature != nil {
			if d.Signature.Type, err = r.typ(d.Signature.Type, d.Signature.Line); err != nil {
				return err
			}
		}
		if d.Body, err = r.expr(d.Body); err != nil {
			return diag.AtLine(err, d.Line)
		}
	}
	return nil
}

func (r *resolver) impl(impl ast.ImplDecl) (ast.ImplDecl, error) {
	var err error
	if impl.Trait, err = r.typeOrTrait(symbol.Trait, impl.TraitName, impl.Line); err != nil {
		return impl, err
	}
	if impl.TargetType, err = r.typ(impl.TargetType, impl.Line); err != nil {
		return impl, err
	}
	methods := make([]ast.ImplMethod, len(impl.Methods))
	for i, m := range impl.Methods {
		m.Sym = r.methods[impl.Trait][m.Name]
		if m.Body, err = r.expr(m.Body); err != nil {
			return impl, diag.AtLine(err, m.Line)
		}
		methods[i] = m
	}
	impl.Methods = methods
	return impl, nil
}

// tests resolves the tests of the module.
func (r *resolver) tests() error {
	for _, t := range r.Tests {
		if err := r.test(t); err != nil {
			return diag.AtLine(err, t.Line)
		}
	}
	return nil
}

func (r *resolver) test(t *Test) error {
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
		var err error
		switch e := expr.(type) {
		case ast.Import:
			if e.Alias != "" && !aliases[e.Alias] {
				aliases[e.Alias] = true
				delete(r.top.aliases, e.Alias)
			}
			var m *Module
			m, err = r.importModule(e, func(s *symbol.Symbol, name string, line int) error {
				key := kindName(s.Kind) + " " + name
				if other := imported[key]; other != nil && other != s {
					return errorAt(line, "this test imports '%s' twice, from %s and from %s", name, other.Module, s.Module)
				}
				imported[key] = s
				r.bindImported(s, name)
				return nil
			})
			if err == nil {
				t.Imports = appendNew(t.Imports, m)
			}
		case ast.Let:
			if e.InExpr == nil {
				expr, err = r.let(e)
			} else {
				expr, err = r.expr(e)
			}
		case ast.LetRec:
			if e.InExpr == nil {
				expr, err = r.letRec(e)
			} else {
				expr, err = r.expr(e)
			}
		case ast.LetPat:
			if e.InExpr == nil {
				expr, err = r.letPat(e)
			} else {
				expr, err = r.expr(e)
			}
		default:
			expr, err = r.expr(e)
		}
		if err != nil {
			return diag.AtLine(err, ast.LineOf(expr))
		}
		body = append(body, expr)
	}
	t.Body = body
	t.scope = r.top
	return nil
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

func (r *resolver) exprs(exprs []ast.Expr) ([]ast.Expr, error) {
	out := make([]ast.Expr, len(exprs))
	for i, e := range exprs {
		var err error
		if out[i], err = r.expr(e); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// expr returns an expression with the symbols of its names filled in.
func (r *resolver) expr(expr ast.Expr) (ast.Expr, error) {
	resolved, err := r.exprInside(expr)
	return resolved, diag.AtLine(err, ast.LineOf(expr))
}

func (r *resolver) exprInside(expr ast.Expr) (ast.Expr, error) {
	var err error
	// of resolves a part. After an error it does nothing
	of := func(part ast.Expr) ast.Expr {
		if err != nil {
			return nil
		}
		part, err = r.expr(part)
		return part
	}
	switch e := expr.(type) {
	case ast.IntLit, ast.FloatLit, ast.StringLit, ast.BoolLit, ast.UnitLit:
		return e, nil

	case ast.Var:
		e.Sym, err = r.value(e.Name, e.Line)
		return e, err
	case ast.DotAccess:
		name := e.ModuleName + "." + e.FieldName
		s, err := r.value(name, e.Line)
		return ast.Var{Name: name, Line: e.Line, Sym: s, At: e.At}, err
	case ast.TypeMember:
		if e.Sym, err = r.typeOrTrait(symbol.Type, e.TypeName, e.Line); err != nil {
			d := diag.Of(err)
			d.Msg = fmt.Sprintf("in '%s:%s': %s", e.TypeName, e.Member, d.Msg)
			return nil, d
		}
		if m := r.modules[r.Source.DecodeImport()]; m != nil && e.Decodes() {
			if r.testing != nil {
				r.testing.Imports = appendNew(r.testing.Imports, m)
			} else {
				r.Imports = appendNew(r.Imports, m)
			}
		}
		return e, nil

	case ast.StringInterp:
		e.Parts, err = r.exprs(e.Parts)
		return e, err
	case ast.TaggedTemplate:
		if e.Sym, err = r.value(e.Tag, e.Line); err != nil {
			return nil, err
		}
		e.Values, err = r.exprs(e.Values)
		return e, err

	case ast.UnaryMinus:
		e.Expr = of(e.Expr)
		return e, err
	case ast.Binop:
		e.Left, e.Right = of(e.Left), of(e.Right)
		return e, err
	case ast.If:
		e.Cond, e.ThenExpr, e.ElseExpr = of(e.Cond), of(e.ThenExpr), of(e.ElseExpr)
		return e, err
	case ast.App:
		e.Func, e.Arg = of(e.Func), of(e.Arg)
		return e, err
	case ast.ListLit:
		e.Items, err = r.exprs(e.Items)
		return e, err
	case ast.TupleLit:
		e.Items, err = r.exprs(e.Items)
		return e, err
	case ast.Assert:
		e.Expr = of(e.Expr)
		return e, err

	case ast.Fun:
		mark := r.locals.mark()
		if e.Pat == nil {
			e.Sym = r.bind(e.Param, e.ParamAt)
		} else {
			e.Sym = symbol.NewLocal("argument", diag.Span{}) // no name in the source, and nothing can mention it
			if e.Pat, err = r.pattern(e.Pat, int(e.ParamAt.Line)); err != nil {
				return nil, err
			}
		}
		e.Body = of(e.Body)
		r.locals.reset(mark)
		return e, err

	case ast.Match:
		e.Scrutinee = of(e.Scrutinee)
		if err != nil {
			return nil, err
		}
		arms := make([]ast.MatchArm, len(e.Arms))
		for i, arm := range e.Arms {
			mark := r.locals.mark()
			if arm.Pat, err = r.pattern(arm.Pat, arm.Line); err != nil {
				return nil, err
			}
			arm.Body = of(arm.Body)
			r.locals.reset(mark)
			if err != nil {
				return nil, err
			}
			arms[i] = arm
		}
		e.Arms = arms
		return e, nil

	case ast.Let, ast.LetRec, ast.LetPat, ast.Do, ast.Bind:
		return r.localDefinition(e)

	case ast.RecordCreate:
		if e.Sym, err = r.constructor(e.TypeName, e.Line, unknownRecord); err != nil {
			return nil, err
		}
		fields := make([]ast.RecordFieldExpr, len(e.Fields))
		for i, f := range e.Fields {
			fields[i] = ast.RecordFieldExpr{Name: f.Name, Value: of(f.Value)}
		}
		e.Fields = fields
		return e, err
	case ast.FieldAccess:
		e.Record = of(e.Record)
		return e, err
	case ast.RecordUpdate:
		e.Record = of(e.Record)
		updates := make([]ast.RecordFieldUpdate, len(e.Updates))
		for i, u := range e.Updates {
			updates[i] = ast.RecordFieldUpdate{Path: u.Path, Value: of(u.Value)}
		}
		e.Updates = updates
		return e, err

	case ast.TypeDecl, ast.Import, ast.Export, ast.TraitDecl, ast.ImplDecl, ast.TypeAnnotation, ast.ExternalDecl, ast.PlatformDecl, ast.TestDecl:
		return nil, errorAt(0, "this declaration can only stand at the top level of a module")
	}
	return nil, errorAt(0, "unknown expression %T", expr)
}

// bind makes a new local name visible.
func (r *resolver) bind(name string, at diag.Span) *symbol.Symbol {
	s := symbol.NewLocal(name, at)
	r.locals.bind(name, s)
	return s
}

// localDefinition resolves a let with what comes after its in.
func (r *resolver) localDefinition(expr ast.Expr) (ast.Expr, error) {
	noIn := errorAt(0, "this let has no 'in': write 'in', and then what the let gives")
	mark := r.locals.mark()
	defer func() { r.locals.reset(mark) }()
	switch e := expr.(type) {
	case ast.Let:
		if e.InExpr == nil {
			return nil, noIn
		}
		e, err := r.let(e)
		if err != nil {
			return nil, err
		}
		e.InExpr, err = r.expr(e.InExpr)
		return e, err
	case ast.LetRec:
		if e.InExpr == nil {
			return nil, noIn
		}
		e, err := r.letRec(e)
		if err != nil {
			return nil, err
		}
		e.InExpr, err = r.expr(e.InExpr)
		return e, err
	case ast.LetPat:
		if e.InExpr == nil {
			return nil, noIn
		}
		e, err := r.letPat(e)
		if err != nil {
			return nil, err
		}
		e.InExpr, err = r.expr(e.InExpr)
		return e, err
	case ast.Do:
		if e.InExpr == nil {
			return nil, noIn
		}
		var err error
		if e.Body, err = r.expr(e.Body); err != nil {
			return nil, err
		}
		e.InExpr, err = r.expr(e.InExpr)
		return e, err
	case ast.Bind:
		if e.InExpr == nil {
			return nil, noIn
		}
		var err error
		if e.Body, err = r.expr(e.Body); err != nil {
			return nil, err
		}
		if e.Pat, err = r.pattern(e.Pat, e.Line); err != nil {
			return nil, err
		}
		e.InExpr, err = r.expr(e.InExpr)
		return e, err
	}
	return nil, errorAt(0, "unknown definition %T", expr)
}

// let, letRec and letPat resolve a local definition and make its names visible.

func (r *resolver) let(e ast.Let) (ast.Let, error) {
	var err error
	if e.Signature, err = r.signature(e.Signature); err != nil {
		return e, err
	}
	if e.Recursive {
		e.Sym = r.bind(e.Name, e.NameAt)
	}
	if e.Body, err = r.expr(e.Body); err != nil {
		return e, err
	}
	if !e.Recursive {
		e.Sym = r.bind(e.Name, e.NameAt)
	}
	return e, nil
}

// signature resolves the types that the signature of a local definition names. There can be none.
func (r *resolver) signature(s *ast.TypeAnnotation) (*ast.TypeAnnotation, error) {
	if s == nil {
		return nil, nil
	}
	resolved := *s // tests and other modules can share the syntax tree
	var err error
	resolved.Type, err = r.typ(s.Type, s.Line)
	return &resolved, err
}

func (r *resolver) letRec(e ast.LetRec) (ast.LetRec, error) {
	bindings := make([]ast.LetRecBinding, len(e.Bindings))
	names := map[string]bool{}
	for i, b := range e.Bindings {
		if names[b.Name] && b.Name != "_" {
			return e, errorAt(b.Line, "this let rec defines '%s' twice", b.Name)
		}
		names[b.Name] = true
		b.Sym = r.bind(b.Name, b.NameAt)
		bindings[i] = b
	}
	for i, b := range bindings {
		var err error
		if bindings[i].Signature, err = r.signature(b.Signature); err != nil {
			return e, err
		}
		if bindings[i].Body, err = r.expr(b.Body); err != nil {
			return e, diag.AtLine(err, b.Line)
		}
	}
	e.Bindings = bindings
	return e, nil
}

func (r *resolver) letPat(e ast.LetPat) (ast.LetPat, error) {
	var err error
	if e.Body, err = r.expr(e.Body); err != nil {
		return e, err
	}
	e.Pat, err = r.pattern(e.Pat, e.Line)
	return e, err
}

// ---------------------------------------------------------------------------
// Patterns
// ---------------------------------------------------------------------------

// pattern resolves a pattern and makes its variables visible.
func (r *resolver) pattern(pat ast.Pattern, line int) (ast.Pattern, error) {
	names := map[string]bool{}
	var resolve func(pat ast.Pattern) (ast.Pattern, error)
	all := func(pats []ast.Pattern) ([]ast.Pattern, error) {
		out := make([]ast.Pattern, len(pats))
		for i, p := range pats {
			var err error
			if out[i], err = resolve(p); err != nil {
				return nil, err
			}
		}
		return out, nil
	}
	resolve = func(pat ast.Pattern) (ast.Pattern, error) {
		var err error
		switch p := pat.(type) {
		case ast.PVar:
			if names[p.Name] {
				return nil, errorAt(line, "the pattern uses the name '%s' twice. Give the parts different names and compare them afterwards", p.Name)
			}
			names[p.Name] = true
			p.Sym = r.bind(p.Name, p.At)
			return p, nil
		case ast.PCons:
			if p.Head, err = resolve(p.Head); err != nil {
				return nil, err
			}
			p.Tail, err = resolve(p.Tail)
			return p, err
		case ast.PTuple:
			p.Pats, err = all(p.Pats)
			return p, err
		case ast.PCtor:
			if p.Sym, err = r.constructor(p.Name, line, unknownConstructor); err != nil {
				return nil, err
			}
			p.Args, err = all(p.Args)
			return p, err
		case ast.PRecord:
			if p.Sym, err = r.constructor(p.TypeName, line, unknownRecord); err != nil {
				return nil, err
			}
			fields := make([]ast.PRecordField, len(p.Fields))
			for i, f := range p.Fields {
				fields[i].Name = f.Name
				if fields[i].Pat, err = resolve(f.Pat); err != nil {
					return nil, err
				}
			}
			p.Fields = fields
			return p, nil
		}
		return pat, nil
	}
	return resolve(pat)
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

func (r *resolver) types(syntax []ast.TySyntax, line int) ([]ast.TySyntax, error) {
	out := make([]ast.TySyntax, len(syntax))
	for i, s := range syntax {
		var err error
		if out[i], err = r.typ(s, line); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// typ returns the syntax of a type with the symbols of its names filled in.
func (r *resolver) typ(syntax ast.TySyntax, line int) (ast.TySyntax, error) {
	var err error
	switch t := syntax.(type) {
	case ast.TyName:
		if s := lowercaseTypes[t.Name]; s != nil {
			t.Sym = s
		} else if !isTypeVariable(t.Name) {
			t.Sym, err = r.typeOrTrait(symbol.Type, t.Name, line)
		}
		return t, err
	case ast.TyApp:
		if t.Sym, err = r.typeOrTrait(symbol.Type, t.Name, line); err != nil {
			return nil, err
		}
		t.Args, err = r.types(t.Args, line)
		return t, err
	case ast.TyFun:
		if t.Arg, err = r.typ(t.Arg, line); err != nil {
			return nil, err
		}
		t.Ret, err = r.typ(t.Ret, line)
		return t, err
	case ast.TyList:
		t.Elem, err = r.typ(t.Elem, line)
		return t, err
	case ast.TyTuple:
		t.Elems, err = r.types(t.Elems, line)
		return t, err
	case ast.TyConstrained:
		constraints := make([]ast.TyConstraint, len(t.Constraints))
		for i, c := range t.Constraints {
			if c.Sym, err = r.typeOrTrait(symbol.Trait, c.Trait, line); err != nil {
				return nil, err
			}
			constraints[i] = c
		}
		t.Constraints = constraints
		t.Inner, err = r.typ(t.Inner, line)
		return t, err
	}
	return syntax, nil // () and records, about which the checker complains
}
