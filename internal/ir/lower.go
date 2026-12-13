package ir

import (
	"fmt"
	"slices"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/modules"
	"github.com/maggisk/rexlang/internal/resolve"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// Options says what to lower, and what the type checker knows.
type Options struct {
	// Tests includes the tests of the entry module. Otherwise the result starts
	// with its main.
	Tests bool
	// TypeOf returns the type of what a module defines. It can be nil.
	TypeOf func(*symbol.Symbol) types.Scheme
}

// Lower turns a resolved and checked program into IR. Everything comes after
// what it uses, as far as possible.
func Lower(p *resolve.Program, options Options) (*Program, error) {
	entry := p.Entries[0]
	l := &lowerer{Options: options, entry: entry.Source}
	prog := &Program{}
	for _, m := range p.Modules {
		if m.Source.ForTests && !options.Tests {
			continue
		}
		if err := l.module(m); err != nil {
			return nil, m.Source.Report(err)
		}
	}
	if !options.Tests {
		prog.Main = entry.Main()
	} else {
		l.source = entry.Source
		for _, t := range entry.Tests {
			body, err := l.lowerExprList(t.Body)
			if err != nil {
				return nil, entry.Source.Report(err)
			}
			l.decls = append(l.decls, DTest{Name: t.Name, Body: body})
		}
	}
	prog.Decls = l.decls
	return prog, nil
}

// lowerer holds the state of lowering a program.
type lowerer struct {
	Options
	entry  *modules.Module
	source *modules.Module // of the module that is being lowered
	decls  []Decl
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

// fresh returns a new variable that the source does not have.
func (l *lowerer) fresh(name string) *symbol.Symbol { return symbol.NewLocal("_"+name, diag.Span{}) }

// Types returns the types of a module that exist in the generated code.
func Types(m *resolve.Module) []DType {
	// Companion files can also use these types
	public := m.Source.Companion != nil || m.ID.IsStd(symbol.PreludePath) || m.ID.IsStd("Maybe") || m.ID.IsStd("Result")
	var types []DType
	for _, t := range m.Types {
		if t.AliasType != nil || t.External {
			continue
		}
		d := DType{Sym: t.Sym, Record: t.RecordCtor, Public: public}
		for _, c := range t.Ctors {
			d.Ctors = append(d.Ctors, CtorDef{Sym: c.Sym, Args: len(c.ArgTypes)})
		}
		for _, f := range t.RecordFields {
			d.Fields = append(d.Fields, f.Name)
		}
		types = append(types, d)
	}
	return types
}

func (l *lowerer) module(m *resolve.Module) error {
	l.source = m.Source
	for _, t := range Types(m) {
		l.decls = append(l.decls, t)
	}
	for _, e := range m.Externals {
		d := DExternal{Sym: e.Sym}
		if l.TypeOf != nil {
			d.Ty = l.TypeOf(e.Sym).Ty
		}
		l.decls = append(l.decls, d)
	}
	for _, g := range m.Order() {
		var d Decl
		var err error
		switch {
		case g.Impl != nil:
			d, err = l.impl(g.Impl)
		case len(g.Definitions) == 1:
			var body Expr
			body, err = l.lowerExpr(g.Definitions[0].Body)
			d = DLet{Sym: g.Definitions[0].Sym, Body: body}
		default:
			bindings := make([]ast.LetRecBinding, len(g.Definitions))
			for i, def := range g.Definitions {
				bindings[i] = ast.LetRecBinding{Sym: def.Sym, Body: def.Body}
			}
			var group []RecBinding
			group, err = l.bindings(bindings)
			d = DLetRec{Bindings: group}
		}
		if err != nil {
			return err
		}
		l.decls = append(l.decls, d)
	}
	return nil
}

func (l *lowerer) impl(impl *ast.ImplDecl) (Decl, error) {
	d := DImpl{Trait: impl.Trait, Target: targetOf(impl.TargetType)}
	for _, m := range impl.Methods {
		body, err := l.lowerExpr(m.Body)
		if err != nil {
			return nil, err
		}
		d.Methods = append(d.Methods, ImplMethodDef{Sym: m.Sym, Body: body})
	}
	return d, nil
}

// targetOf returns what an impl is for.
func targetOf(syntax ast.TySyntax) types.Target {
	switch t := syntax.(type) {
	case ast.TyName:
		return types.Target{Type: t.Sym}
	case ast.TyApp:
		return types.Target{Type: t.Sym}
	case ast.TyList:
		return types.Target{Type: symbol.List}
	case ast.TyTuple:
		return types.Target{Type: symbol.Tuple, Size: len(t.Elems)}
	}
	return types.Target{Type: symbol.Unit}
}

// bindings lowers definitions that can use each other.
func (l *lowerer) bindings(defs []ast.LetRecBinding) ([]RecBinding, error) {
	out := make([]RecBinding, len(defs))
	for i, d := range defs {
		body, err := l.lowerExpr(d.Body)
		if err != nil {
			return nil, err
		}
		out[i] = RecBinding{Sym: d.Sym, Bind: recursive(body)}
	}
	return out, nil
}

// recursive returns the value of a recursive definition, which is meant to be a
// function. A constant becomes a function without a parameter that is used.
func recursive(body Expr) CExpr {
	if e, ok := body.(EComplex); ok {
		return e.C
	}
	return CLambda{Param: symbol.NewLocal("_", diag.Span{}), Body: body}
}

// lowerExprList lowers the steps of a test, threading them as
// let _ = e1 in let _ = e2 in ... en
func (l *lowerer) lowerExprList(exprs []ast.Expr) (Expr, error) {
	exprs = slices.DeleteFunc(slices.Clone(exprs), func(e ast.Expr) bool { _, ok := e.(ast.Import); return ok })
	return l.lowerSteps(exprs)
}

func (l *lowerer) lowerSteps(exprs []ast.Expr) (Expr, error) {
	if len(exprs) == 0 {
		return EAtom{A: AUnit{}}, nil
	}
	if len(exprs) == 1 {
		if last, ok := withoutName(exprs[0]); ok {
			return l.lowerExpr(last)
		}
	}
	// If the first expression is a let/let-rec/let-pat without `in`, thread the
	// rest of the list as its continuation so names are preserved.
	switch e := exprs[0].(type) {
	case ast.Let:
		if e.InExpr == nil {
			rest, err := l.lowerSteps(exprs[1:])
			if err != nil {
				return nil, err
			}
			bind, err := l.lowerExpr(e.Body)
			if err != nil {
				return nil, err
			}
			if e.Recursive {
				return ELetRec{Bindings: []RecBinding{{Sym: e.Sym, Bind: recursive(bind)}}, Body: rest}, nil
			}
			return l.wrapExpr(bind, e.Sym, rest), nil
		}
	case ast.LetRec:
		if e.InExpr == nil {
			rest, err := l.lowerSteps(exprs[1:])
			if err != nil {
				return nil, err
			}
			bindings, err := l.bindings(e.Bindings)
			return ELetRec{Bindings: bindings, Body: rest}, err
		}
	case ast.LetPat:
		if e.InExpr == nil {
			rest, err := l.lowerSteps(exprs[1:])
			if err != nil {
				return nil, err
			}
			bind, err := l.lowerExpr(e.Body)
			if err != nil {
				return nil, err
			}
			pat := lowerPattern(e.Pat)
			tmp := l.fresh("pat")
			inner := l.wrapExpr(bind, tmp, EComplex{C: CMatch{
				Scrutinee: AVar{Sym: tmp},
				Arms:      []MatchArm{{Pat: pat, Body: rest}},
			}})
			return inner, nil
		}
	}

	// Thread: let _ = e1 in (let _ = e2 in ... en)
	rest, err := l.lowerSteps(exprs[1:])
	if err != nil {
		return nil, err
	}
	lowered, err := l.lowerExpr(exprs[0])
	if err != nil {
		return nil, err
	}
	// If lowered is already a simple atom, wrap in a let _ = ...
	switch f := lowered.(type) {
	case EAtom:
		_ = f // discard the value, proceed to rest
		return rest, nil
	case EComplex:
		return ELet{Sym: symbol.NewLocal("_", diag.Span{}), Bind: f.C, Body: rest}, nil
	default:
		// Wrap in a temporary
		tmp := l.fresh("seq")
		return l.wrapExpr(lowered, tmp, rest), nil
	}
}

// withoutName returns the last step of a test as an expression. If it is a
// definition, nothing uses the name, so all that counts is working out the value.
// It returns false for definitions that use themselves.
func withoutName(step ast.Expr) (ast.Expr, bool) {
	switch e := step.(type) {
	case ast.Let:
		if e.InExpr == nil {
			usesItself := false
			resolve.Mentions(e.Body, func(s *symbol.Symbol) { usesItself = usesItself || s == e.Sym })
			return e.Body, !usesItself
		}
	case ast.LetPat:
		if e.InExpr == nil {
			return e.Body, true
		}
	case ast.LetRec:
		return e, e.InExpr != nil
	}
	return step, true
}

// lowerExpr converts an AST expression to an IR expression in ANF.
// The result is in ANF: complex subexpressions are named via let bindings.
func (l *lowerer) lowerExpr(expr ast.Expr) (Expr, error) {
	switch e := expr.(type) {
	// --- Atoms (already values) ---
	case ast.IntLit:
		return EAtom{A: AInt{Value: e.Value}}, nil
	case ast.FloatLit:
		return EAtom{A: AFloat{Value: e.Value}}, nil
	case ast.StringLit:
		return EAtom{A: AString{Value: e.Value}}, nil
	case ast.BoolLit:
		return EAtom{A: ABool{Value: e.Value}}, nil
	case ast.UnitLit:
		return EAtom{A: AUnit{}}, nil
	case ast.Var:
		return EAtom{A: AVar{Sym: e.Sym}}, nil

	// --- Unary minus ---
	case ast.UnaryMinus:
		return l.normalizeUnary(e)

	// --- Binary operators ---
	case ast.Binop:
		return l.normalizeBinop(e)

	// --- Function application ---
	case ast.App:
		return l.normalizeApp(e)

	// --- Lambda ---
	case ast.Fun:
		body, err := l.lowerExpr(e.Body)
		if err != nil {
			return nil, err
		}
		return EComplex{C: CLambda{Param: e.Sym, Body: body}}, nil

	// --- If ---
	case ast.If:
		return l.normalizeIf(e)

	// --- Match ---
	case ast.Match:
		return l.normalizeMatch(e)

	// --- Let ---
	case ast.Let:
		return l.normalizeLet(e)

	// --- LetRec ---
	case ast.LetRec:
		return l.normalizeLetRec(e)

	// --- LetPat ---
	case ast.LetPat:
		return l.normalizeLetPat(e)

	// --- List literal ---
	case ast.ListLit:
		return l.normalizeList(e)

	// --- Tuple literal ---
	case ast.TupleLit:
		return l.normalizeTuple(e)

	// --- String interpolation ---
	case ast.StringInterp:
		return l.normalizeStringInterp(e)
	case ast.TaggedTemplate:
		return l.normalizeTaggedTemplate(e)

	// --- Records ---
	case ast.RecordCreate:
		return l.normalizeRecordCreate(e)
	case ast.FieldAccess:
		return l.normalizeFieldAccess(e)
	case ast.RecordUpdate:
		return l.normalizeRecordUpdate(e)

	// --- Static type member (Type:member) ---
	case ast.TypeMember:
		return EAtom{A: AImplRef{Method: e.Method.Sym, Target: types.Target{Type: e.Sym}}}, nil

	// --- Assert ---
	case ast.Assert:
		return l.normalize(e.Expr, func(a Atom) (Expr, error) {
			return EComplex{C: CAssert{Expr: a, At: l.at(e.Line)}}, nil
		})

	default:
		return nil, fmt.Errorf("unsupported expression in IR lowering: %T", expr)
	}
}

// ---------------------------------------------------------------------------
// Normalization helpers — convert AST nodes to ANF
// ---------------------------------------------------------------------------

// normalize converts an AST expression to an atom, inserting let bindings
// for complex subexpressions. It calls the continuation with the atom and
// builds up the let chain.
func (l *lowerer) normalize(expr ast.Expr, k func(Atom) (Expr, error)) (Expr, error) {
	ir, err := l.lowerExpr(expr)
	if err != nil {
		return nil, err
	}
	switch e := ir.(type) {
	case EAtom:
		return k(e.A)
	case EComplex:
		tmp := l.fresh("t")
		a, err := k(AVar{Sym: tmp})
		if err != nil {
			return nil, err
		}
		return ELet{Sym: tmp, Bind: e.C, Body: a}, nil
	default:
		// General case: bind to a temp
		tmp := l.fresh("t")
		rest, err := k(AVar{Sym: tmp})
		if err != nil {
			return nil, err
		}
		return l.wrapExpr(ir, tmp, rest), nil
	}
}

// wrapExpr wraps an IR expression in let bindings to make it produce a named atom.
func (l *lowerer) wrapExpr(ir Expr, name *symbol.Symbol, body Expr) Expr {
	switch e := ir.(type) {
	case EAtom:
		return ELet{Sym: name, Bind: CAtom{A: e.A}, Body: body}
	case EComplex:
		return ELet{Sym: name, Bind: e.C, Body: body}
	case ELet:
		// Nest: let x = ... in (let name = <inner result> in body)
		e.Body = l.wrapExpr(e.Body, name, body)
		return e
	case ELetRec:
		e.Body = l.wrapExpr(e.Body, name, body)
		return e
	default:
		return ir
	}
}

func (l *lowerer) normalizeApp(e ast.App) (Expr, error) {
	return l.normalize(e.Func, func(fn Atom) (Expr, error) {
		return l.normalize(e.Arg, func(arg Atom) (Expr, error) {
			return EComplex{C: CApp{Func: fn, Arg: arg}}, nil
		})
	})
}

func (l *lowerer) normalizeBinop(e ast.Binop) (Expr, error) {
	// Short-circuit: && and || must not evaluate the right side eagerly
	if e.Op == "And" {
		return l.normalize(e.Left, func(left Atom) (Expr, error) {
			thenBranch, err := l.lowerExpr(e.Right)
			if err != nil {
				return nil, err
			}
			return EComplex{C: CIf{Cond: left, Then: thenBranch, Else: EAtom{A: ABool{Value: false}}}}, nil
		})
	}
	if e.Op == "Or" {
		return l.normalize(e.Left, func(left Atom) (Expr, error) {
			elseBranch, err := l.lowerExpr(e.Right)
			if err != nil {
				return nil, err
			}
			return EComplex{C: CIf{Cond: left, Then: EAtom{A: ABool{Value: true}}, Else: elseBranch}}, nil
		})
	}
	return l.normalize(e.Left, func(left Atom) (Expr, error) {
		return l.normalize(e.Right, func(right Atom) (Expr, error) {
			return EComplex{C: CBinop{Op: e.Op, Left: left, Right: right}}, nil
		})
	})
}

func (l *lowerer) normalizeUnary(e ast.UnaryMinus) (Expr, error) {
	return l.normalize(e.Expr, func(a Atom) (Expr, error) {
		return EComplex{C: CUnaryMinus{Expr: a}}, nil
	})
}

func (l *lowerer) normalizeIf(e ast.If) (Expr, error) {
	return l.normalize(e.Cond, func(cond Atom) (Expr, error) {
		thenBr, err := l.lowerExpr(e.ThenExpr)
		if err != nil {
			return nil, err
		}
		elseBr, err := l.lowerExpr(e.ElseExpr)
		if err != nil {
			return nil, err
		}
		return EComplex{C: CIf{Cond: cond, Then: thenBr, Else: elseBr}}, nil
	})
}

func (l *lowerer) normalizeMatch(e ast.Match) (Expr, error) {
	return l.normalize(e.Scrutinee, func(scrut Atom) (Expr, error) {
		var arms []MatchArm
		for _, arm := range e.Arms {
			pat := lowerPattern(arm.Pat)
			body, err := l.lowerExpr(arm.Body)
			if err != nil {
				return nil, err
			}
			arms = append(arms, MatchArm{Pat: pat, Body: body})
		}
		return EComplex{C: CMatch{Scrutinee: scrut, Arms: arms}}, nil
	})
}

func (l *lowerer) normalizeLet(e ast.Let) (Expr, error) {
	bind, err := l.lowerExpr(e.Body)
	if err != nil {
		return nil, err
	}
	cont, err := l.lowerExpr(e.InExpr)
	if err != nil {
		return nil, err
	}
	// If recursive, produce ELetRec so codegen can handle self-capture
	if e.Recursive {
		return ELetRec{Bindings: []RecBinding{{Sym: e.Sym, Bind: recursive(bind)}}, Body: cont}, nil
	}
	return l.wrapExpr(bind, e.Sym, cont), nil
}

func (l *lowerer) normalizeLetRec(e ast.LetRec) (Expr, error) {
	bindings, err := l.bindings(e.Bindings)
	if err != nil {
		return nil, err
	}
	cont, err := l.lowerExpr(e.InExpr)
	if err != nil {
		return nil, err
	}
	return ELetRec{Bindings: bindings, Body: cont}, nil
}

func (l *lowerer) normalizeLetPat(e ast.LetPat) (Expr, error) {
	bind, err := l.lowerExpr(e.Body)
	if err != nil {
		return nil, err
	}
	cont, err := l.lowerExpr(e.InExpr)
	if err != nil {
		return nil, err
	}
	// Pattern let — for now, treat as a single match arm
	pat := lowerPattern(e.Pat)
	tmp := l.fresh("pat")
	matchExpr := EComplex{C: CMatch{
		Scrutinee: AVar{Sym: tmp},
		Arms:      []MatchArm{{Pat: pat, Body: cont}},
	}}
	return l.wrapExpr(bind, tmp, matchExpr), nil
}

func (l *lowerer) normalizeList(e ast.ListLit) (Expr, error) {
	return l.normalizeAtoms(e.Items, func(atoms []Atom) (Expr, error) {
		return EComplex{C: CList{Items: atoms}}, nil
	})
}

func (l *lowerer) normalizeTuple(e ast.TupleLit) (Expr, error) {
	return l.normalizeAtoms(e.Items, func(atoms []Atom) (Expr, error) {
		return EComplex{C: CTuple{Items: atoms}}, nil
	})
}

func (l *lowerer) normalizeStringInterp(e ast.StringInterp) (Expr, error) {
	return l.normalizeAtoms(e.Parts, func(atoms []Atom) (Expr, error) {
		return EComplex{C: CStringInterp{Parts: atoms}}, nil
	})
}

func (l *lowerer) normalizeTaggedTemplate(e ast.TaggedTemplate) (Expr, error) {
	// Desugar to: tag ["s1", "s2", ...] [v1, v2, ...]
	return l.normalizeAtoms(e.Values, func(valAtoms []Atom) (Expr, error) {
		strAtoms := make([]Atom, len(e.Strings))
		for i, s := range e.Strings {
			strAtoms[i] = AString{Value: s}
		}
		strListName := l.fresh("strs")
		valListName := l.fresh("vals")
		partialName := l.fresh("tag")
		return ELet{
			Sym:  strListName,
			Bind: CList{Items: strAtoms},
			Body: ELet{
				Sym:  valListName,
				Bind: CList{Items: valAtoms},
				Body: ELet{
					Sym:  partialName,
					Bind: CApp{Func: AVar{Sym: e.Sym}, Arg: AVar{Sym: strListName}},
					Body: EComplex{C: CApp{Func: AVar{Sym: partialName}, Arg: AVar{Sym: valListName}}},
				},
			},
		}, nil
	})
}

func (l *lowerer) normalizeRecordCreate(e ast.RecordCreate) (Expr, error) {
	fieldExprs := make([]ast.Expr, len(e.Fields))
	for i, f := range e.Fields {
		fieldExprs[i] = f.Value
	}
	return l.normalizeAtoms(fieldExprs, func(atoms []Atom) (Expr, error) {
		var fields []FieldInit
		for i, f := range e.Fields {
			fields = append(fields, FieldInit{Name: f.Name, Value: atoms[i]})
		}
		return EComplex{C: CRecord{Type: e.Sym.Owner, Fields: fields}}, nil
	})
}

func (l *lowerer) normalizeFieldAccess(e ast.FieldAccess) (Expr, error) {
	return l.normalize(e.Record, func(rec Atom) (Expr, error) {
		return EComplex{C: CFieldAccess{Record: rec, Field: e.Field, Type: e.Type.Sym}}, nil
	})
}

func (l *lowerer) normalizeRecordUpdate(e ast.RecordUpdate) (Expr, error) {
	// Normalize the record expression and all update values
	return l.normalize(e.Record, func(rec Atom) (Expr, error) {
		updateExprs := make([]ast.Expr, len(e.Updates))
		for i, u := range e.Updates {
			updateExprs[i] = u.Value
		}
		return l.normalizeAtoms(updateExprs, func(atoms []Atom) (Expr, error) {
			var updates []FieldUpdate
			for i, u := range e.Updates {
				types := make([]*symbol.Symbol, len(u.Types))
				for j, t := range u.Types {
					types[j] = t.Sym
				}
				updates = append(updates, FieldUpdate{Path: u.Path, Types: types, Value: atoms[i]})
			}
			return EComplex{C: CRecordUpdate{Record: rec, Updates: updates}}, nil
		})
	})
}

// normalizeAtoms normalizes a list of AST expressions to atoms, threading
// let bindings for complex ones, then calls the continuation with all atoms.
func (l *lowerer) normalizeAtoms(exprs []ast.Expr, k func([]Atom) (Expr, error)) (Expr, error) {
	atoms := make([]Atom, len(exprs))
	return l.normalizeAtomsHelper(exprs, atoms, 0, k)
}

func (l *lowerer) normalizeAtomsHelper(exprs []ast.Expr, atoms []Atom, idx int, k func([]Atom) (Expr, error)) (Expr, error) {
	if idx >= len(exprs) {
		return k(atoms)
	}
	return l.normalize(exprs[idx], func(a Atom) (Expr, error) {
		atoms[idx] = a
		return l.normalizeAtomsHelper(exprs, atoms, idx+1, k)
	})
}

// ---------------------------------------------------------------------------
// Pattern lowering (AST patterns → IR patterns)
// ---------------------------------------------------------------------------

func lowerPattern(pat ast.Pattern) Pattern {
	switch p := pat.(type) {
	case ast.PWild:
		return PWild{}
	case ast.PUnit:
		return PUnit{}
	case ast.PVar:
		return PVar{Sym: p.Sym}
	case ast.PInt:
		return PInt{Value: p.Value}
	case ast.PFloat:
		return PFloat{Value: p.Value}
	case ast.PString:
		return PString{Value: p.Value}
	case ast.PBool:
		return PBool{Value: p.Value}
	case ast.PNil:
		return PNil{}
	case ast.PCons:
		return PCons{Head: lowerPattern(p.Head), Tail: lowerPattern(p.Tail)}
	case ast.PTuple:
		pats := make([]Pattern, len(p.Pats))
		for i, sub := range p.Pats {
			pats[i] = lowerPattern(sub)
		}
		return PTuple{Pats: pats}
	case ast.PCtor:
		args := make([]Pattern, len(p.Args))
		for i, sub := range p.Args {
			args[i] = lowerPattern(sub)
		}
		return PCtor{Sym: p.Sym, Args: args}
	case ast.PRecord:
		fields := make([]PRecordField, len(p.Fields))
		for i, f := range p.Fields {
			fields[i] = PRecordField{Name: f.Name, Pat: lowerPattern(f.Pat)}
		}
		return PRecord{Type: p.Sym.Owner, Fields: fields}
	default:
		return PWild{}
	}
}
