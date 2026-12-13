package ir

import (
	"fmt"
	"strings"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// This file prints IR, for tests and for looking at it. As in the text of a typed tree,
// a name is followed by the types that it is used at and the evidence (see
// core.Binding.String).

// printer gives type parameters names that stay the same in a declaration.
type printer struct{ *core.Printer }

// definition returns a definition up to its value.
func (p printer) definition(s *symbol.Symbol, scheme types.Scheme, perUse bool) string {
	text := s.Name + p.Scheme(scheme)
	if perUse {
		text += " per use"
	}
	return text
}

func indent(level int) string {
	return strings.Repeat("  ", level)
}

func (p printer) expr(expr Expr, level int) string {
	switch e := expr.(type) {
	case EAtom:
		return p.atom(e.A)
	case EComplex:
		return p.cexpr(e.C, level)
	case ELet:
		bind := p.cexpr(e.Bind, level+1)
		body := p.expr(e.Body, level)
		return fmt.Sprintf("let %s = %s\nin %s", p.definition(e.Sym, e.Scheme, e.PerUse), bind, body)
	case ELetRec:
		var parts []string
		for _, b := range e.Bindings {
			parts = append(parts, fmt.Sprintf("%s = %s", p.definition(b.Sym, b.Scheme, false), p.cexpr(b.Bind, level+1)))
		}
		body := p.expr(e.Body, level)
		return fmt.Sprintf("let rec %s\nin %s", strings.Join(parts, "\n    and "), body)
	default:
		return fmt.Sprintf("<?%T>", expr)
	}
}

func (p printer) atom(a Atom) string {
	switch v := a.(type) {
	case AVar:
		return v.Sym.Name + p.Types(v.Types) + p.Evidence(v.Evidence)
	case AInt:
		return fmt.Sprintf("%d", v.Value)
	case AFloat:
		return fmt.Sprintf("%g", v.Value)
	case AString:
		return fmt.Sprintf("%q", v.Value)
	case ABool:
		if v.Value {
			return "true"
		}
		return "false"
	case AUnit:
		return "()"
	case AImplRef:
		return fmt.Sprintf("%s:%s", v.Target, v.Method.Name) + p.Types(v.Types) + p.Evidence(v.Evidence)
	default:
		return fmt.Sprintf("<?%T>", a)
	}
}

func (p printer) cexpr(c CExpr, level int) string {
	switch e := c.(type) {
	case CApp:
		return fmt.Sprintf("%s %s", p.atom(e.Func), p.atom(e.Arg))
	case CBinop:
		return fmt.Sprintf("%s %s%s %s", p.atom(e.Left), e.Op, p.number(e.Number), p.atom(e.Right))
	case CUnaryMinus:
		return fmt.Sprintf("-%s%s", p.number(e.Number), p.atom(e.Expr))
	case CIf:
		return fmt.Sprintf("if %s then\n%s  %s\n%selse\n%s  %s",
			p.atom(e.Cond),
			indent(level+1), p.expr(e.Then, level+1),
			indent(level), indent(level+1), p.expr(e.Else, level+1))
	case CMatch:
		var arms []string
		for _, arm := range e.Arms {
			arms = append(arms, fmt.Sprintf("%swhen %s ->\n%s  %s",
				indent(level+1), patternToString(arm.Pat),
				indent(level+1), p.expr(arm.Body, level+2)))
		}
		return fmt.Sprintf("match %s\n%s", p.atom(e.Scrutinee), strings.Join(arms, "\n"))
	case CLambda:
		return fmt.Sprintf("\\%s -> %s", e.Param.Name, p.expr(e.Body, level))
	case CAtom:
		return p.atom(e.A)
	case CRecord:
		var fields []string
		for _, f := range e.Fields {
			fields = append(fields, fmt.Sprintf("%s = %s", f.Name, p.atom(f.Value)))
		}
		return fmt.Sprintf("%s { %s }", e.Type.Name, strings.Join(fields, ", "))
	case CFieldAccess:
		return fmt.Sprintf("%s.%s", p.atom(e.Record), e.Field)
	case CRecordUpdate:
		var updates []string
		for _, u := range e.Updates {
			updates = append(updates, fmt.Sprintf("%s = %s", strings.Join(u.Path, "."), p.atom(u.Value)))
		}
		return fmt.Sprintf("{ %s | %s }", p.atom(e.Record), strings.Join(updates, ", "))
	case CList:
		items := make([]string, len(e.Items))
		for i, a := range e.Items {
			items[i] = p.atom(a)
		}
		return fmt.Sprintf("[%s]", strings.Join(items, ", "))
	case CTuple:
		items := make([]string, len(e.Items))
		for i, a := range e.Items {
			items[i] = p.atom(a)
		}
		return fmt.Sprintf("(%s)", strings.Join(items, ", "))
	case CStringInterp:
		parts := make([]string, len(e.Parts))
		for i, a := range e.Parts {
			parts[i] = p.atom(a)
		}
		return fmt.Sprintf("interp(%s)", strings.Join(parts, " ++ "))
	case CAssert:
		return fmt.Sprintf("assert(%s)", p.atom(e.Expr))
	case CBlock:
		return fmt.Sprintf("{ %s }", p.expr(e.Body, level))
	default:
		return fmt.Sprintf("<?%T>", c)
	}
}

// number returns the evidence of an operator, if it is not just that Int is a number.
func (p printer) number(evidence core.Evidence) string {
	if known, ok := evidence.(core.Number); evidence == nil || ok && known.Type == symbol.Int {
		return ""
	}
	return p.Evidence([]core.Evidence{evidence})
}

func patternToString(p Pattern) string {
	switch v := p.(type) {
	case PWild:
		return "_"
	case PVar:
		return v.Sym.Name
	case PInt:
		return fmt.Sprintf("%d", v.Value)
	case PFloat:
		return fmt.Sprintf("%g", v.Value)
	case PString:
		return fmt.Sprintf("%q", v.Value)
	case PBool:
		if v.Value {
			return "true"
		}
		return "false"
	case PUnit:
		return "()"
	case PNil:
		return "[]"
	case PCons:
		return fmt.Sprintf("[%s | %s]", patternToString(v.Head), patternToString(v.Tail))
	case PTuple:
		pats := make([]string, len(v.Pats))
		for i, sub := range v.Pats {
			pats[i] = patternToString(sub)
		}
		return fmt.Sprintf("(%s)", strings.Join(pats, ", "))
	case PCtor:
		if len(v.Args) == 0 {
			return v.Sym.Name
		}
		args := make([]string, len(v.Args))
		for i, sub := range v.Args {
			args[i] = patternToString(sub)
		}
		return fmt.Sprintf("%s %s", v.Sym.Name, strings.Join(args, " "))
	case PRecord:
		fields := make([]string, len(v.Fields))
		for i, f := range v.Fields {
			fields[i] = fmt.Sprintf("%s = %s", f.Name, patternToString(f.Pat))
		}
		return fmt.Sprintf("%s { %s }", v.Type.Name, strings.Join(fields, ", "))
	default:
		return fmt.Sprintf("<?%T>", p)
	}
}

// DeclToString returns a human-readable string of an IR declaration.
func DeclToString(d Decl) string {
	p := printer{core.NewPrinter()}
	switch decl := d.(type) {
	case DLet:
		return fmt.Sprintf("%s = %s", p.definition(decl.Sym, decl.Scheme, decl.PerUse), p.expr(decl.Body, 0))
	case DLetRec:
		var parts []string
		for _, b := range decl.Bindings {
			parts = append(parts, fmt.Sprintf("%s = %s", p.definition(b.Sym, b.Scheme, false), p.cexpr(b.Bind, 1)))
		}
		return fmt.Sprintf("let rec %s", strings.Join(parts, "\n    and "))
	case DType:
		return fmt.Sprintf("type %s", decl.Sym.Name)
	case DImpl:
		parts := []string{fmt.Sprintf("impl %s %s%s", decl.Trait.Name, decl.Target, p.Scheme(decl.Impl.Scheme))}
		for _, m := range decl.Methods {
			parts = append(parts, fmt.Sprintf("  %s = %s", p.definition(m.Sym, m.Scheme, m.PerUse), p.expr(m.Body, 1)))
		}
		return strings.Join(parts, "\n")
	case DTest:
		return fmt.Sprintf("test %q = %s", decl.Name, p.expr(decl.Body, 1))
	case DExternal:
		return fmt.Sprintf("external %s", decl.Sym.Name)
	default:
		return fmt.Sprintf("<?%T>", d)
	}
}

// ProgramToString returns a human-readable dump of the full IR program.
func ProgramToString(p *Program) string {
	var parts []string
	for _, d := range p.Decls {
		if d == nil {
			continue
		}
		parts = append(parts, DeclToString(d))
	}
	return strings.Join(parts, "\n\n")
}
