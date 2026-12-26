package ir

import (
	"fmt"
	"strings"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// This file prints IR, for tests and for looking at it. A function is followed by the types
// that it is used at in [ ], and by the dictionaries that it gets in { }. f(x, y) is a call with
// all arguments, f(x, ..) one that lacks some, and f x applies a function value. After Waiting, a ~ says what may
// wait for a message: f~, f ~ x and \x ~> y.

// printer gives type parameters names that stay the same in a declaration.
type printer struct {
	*core.Printer
	dicts map[*symbol.Symbol]string // what those of functions are called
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
		return fmt.Sprintf("let %s = %s\nin %s", e.Sym.Name+p.Scheme(e.Scheme), bind, body)
	case EFuncs:
		text := ""
		for _, g := range e.Groups {
			text += "let "
			if g.Joined {
				text += "joined "
			}
			text += p.group(g, level) + "\n"
		}
		return text + "in " + p.expr(e.Body, level)
	case ELetDict:
		return p.dict(e.DictDef) + "\nin " + p.expr(e.Body, level)
	case EJump:
		return "jump " + p.call(e.Callee, e.Args)
	default:
		return fmt.Sprintf("<?%T>", expr)
	}
}

func (p printer) group(g *FuncGroup, level int) string {
	text := ""
	for i, f := range g.Funcs {
		if i > 0 {
			text += "\nand "
		} else if g.Loop {
			text += "loop "
		}
		text += p.function(f, level)
	}
	return text
}

func (p printer) function(f *Func, level int) string {
	text := f.Sym.Name + tilde(f.Waits) + p.Scheme(f.Scheme) + " = \\"
	if len(f.Dicts) > 0 {
		names := make([]string, len(f.Dicts))
		for i, d := range f.Dicts {
			param := strings.Trim(p.Types([]types.Type{d.Param}), "[]")
			p.dicts[d.Sym] = d.Trait.Name + "_" + param
			names[i] = p.dicts[d.Sym] + fixed(d.Fixed)
		}
		text += "{" + strings.Join(names, ", ") + "} "
	}
	for _, param := range f.Params {
		text += param.Sym.Name + fixed(param.Fixed) + " "
	}
	text += "-> "
	for _, d := range f.Entry {
		text += p.dict(d) + "\nin "
	}
	return text + p.expr(f.Body, level)
}

// dict returns how a dictionary is made.
func (p printer) dict(d DictDef) string {
	text := "dict " + d.Sym.Name + " = "
	switch {
	case d.Impl != nil:
		text += d.Impl.name()
	case d.Trait == symbol.Num:
		text += d.Type.Name
	default:
		text += "no value"
	}
	return text + p.dictNames(d.Needs)
}

func (p printer) dictName(d *symbol.Symbol) string {
	if name := p.dicts[d]; name != "" {
		return name
	}
	return d.Name
}

func (p printer) dictNames(dicts []*symbol.Symbol) string {
	if len(dicts) == 0 {
		return ""
	}
	names := make([]string, len(dicts))
	for i, d := range dicts {
		names[i] = p.dictName(d)
	}
	return "{" + strings.Join(names, ", ") + "}"
}

func (p printer) callee(c Callee) string {
	name := c.Sym.Name
	if c.Of != nil {
		name = p.dictName(c.Of) + "." + name
	}
	return name + tilde(c.Waits) + p.Types(c.Types) + p.dictNames(c.Dicts)
}

func tilde(waits bool) string {
	if waits {
		return "~"
	}
	return ""
}

func (p printer) call(c Callee, args []Atom) string {
	texts := make([]string, len(args))
	for i, arg := range args {
		texts[i] = p.atom(arg)
	}
	if len(args) < c.Params {
		texts = append(texts, "..")
	}
	return p.callee(c) + "(" + strings.Join(texts, ", ") + ")"
}

func (p printer) atom(a Atom) string {
	switch v := a.(type) {
	case AVar:
		return v.Sym.Name + p.Types(v.Types)
	case AFunc:
		return p.callee(v.Callee)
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
	default:
		return fmt.Sprintf("<?%T>", a)
	}
}

func (p printer) cexpr(c CExpr, level int) string {
	switch e := c.(type) {
	case CCall:
		return p.call(e.Callee, e.Args)
	case CPartial:
		return p.call(e.Callee, e.Args)
	case CApp:
		space := " "
		if Waits(TypeOf(e.Func), 1) {
			space = " ~ "
		}
		return p.atom(e.Func) + space + p.atom(e.Arg)
	case CBinop:
		return fmt.Sprintf("%s %s%s %s", p.atom(e.Left), e.Op, p.number(e.Num), p.atom(e.Right))
	case CUnaryMinus:
		return fmt.Sprintf("-%s%s", p.number(e.Num), p.atom(e.Expr))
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
		text := "\\"
		for _, param := range e.Params {
			text += param.Sym.Name + " "
		}
		arrow := "-> "
		if Waits(e.Ty, len(e.Params)) {
			arrow = "~> "
		}
		return text + arrow + p.expr(e.Body, level)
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
		parts := []string{p.atom(e.Expr)}
		for _, value := range e.Values {
			parts = append(parts, p.atom(value))
		}
		return fmt.Sprintf("assert(%s)", strings.Join(parts, ", "))
	case CPosition:
		return fmt.Sprintf("position(%s)", p.atom(e.Value))
	case CSameCtor:
		return fmt.Sprintf("sameCtor(%s, %s)", p.atom(e.Left), p.atom(e.Right))
	case CBlock:
		return fmt.Sprintf("{ %s }", p.expr(e.Body, level))
	default:
		return fmt.Sprintf("<?%T>", c)
	}
}

// number returns the dictionary of an operator, if there is one.
func (p printer) number(dict *symbol.Symbol) string {
	if dict == nil {
		return ""
	}
	return p.dictNames([]*symbol.Symbol{dict})
}

// fixed marks what is the same in all rounds of a loop.
func fixed(is bool) string {
	if is {
		return "!"
	}
	return ""
}

func patternToString(p Pattern) string {
	switch v := p.(type) {
	case POr:
		return "(" + strings.Join(each(v.Alts, patternToString), " | ") + ")"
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
	p := printer{core.NewPrinter(), map[*symbol.Symbol]string{}}
	switch decl := d.(type) {
	case DType:
		return fmt.Sprintf("type %s", decl.Sym.Name)
	case DExternal:
		return fmt.Sprintf("external %s", decl.Sym.Name)
	case DTrait:
		text := "trait " + decl.Sym.Name + " ="
		for _, m := range decl.Methods {
			text += fmt.Sprintf(" %s%s/%d", m.Sym.Name, tilde(m.Waits), m.Params)
		}
		return text
	case DImpl:
		text := decl.Impl.name() + p.Scheme(decl.Impl.Decl.Scheme) + " ="
		for _, m := range decl.Impl.Methods {
			text += " " + m.Name
		}
		return text
	case DFuncs:
		return p.group(&decl.FuncGroup, 0)
	case DDict:
		return p.dict(decl.DictDef)
	case DConst:
		return decl.Sym.Name + tilde(decl.Waits) + p.Scheme(decl.Scheme) + " = " + p.expr(decl.Body, 0)
	case DTest:
		if decl.Skip != "" {
			return fmt.Sprintf("test %q does not run: %s", decl.Name, decl.Skip)
		}
		return fmt.Sprintf("test %q%s = %s", decl.Name, tilde(decl.Waits), p.expr(decl.Body, 1))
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
