package core

import (
	"fmt"
	"strings"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/types"
)

// show returns types as text. Type parameters without a name get one.
func show(tys ...types.Type) []string { return types.Printer{}.Types(tys...) }

// String returns a binding as text, for tests and for looking at what the checker
// makes of a program. Every name is followed by the types it is used at and the
// evidence:
//
//	nested [a] (Show a) : Int -> a -> String =
//	    \n -> \x -> ... nested[List a]{Show List[a]{Show a}} ...
func (b *Binding) String() string { return NewPrinter().binding(b, "") }

// String returns an impl as text, in the same way.
func (i *Impl) String() string {
	p := NewPrinter()
	out := fmt.Sprintf("impl %s %s%s", i.Trait.Name, i.Target, p.Scheme(i.Scheme))
	for _, m := range i.Methods {
		out += "\n" + indent(p.binding(m, ""))
	}
	return out
}

// String returns a test as text.
func (t *Test) String() string { return NewPrinter().expr(t.Body) }

// Printer gives type parameters names that stay the same in a whole text.
type Printer struct {
	names map[*types.Param]*types.Param
	taken map[string]bool
}

func NewPrinter() *Printer {
	return &Printer{names: map[*types.Param]*types.Param{}, taken: map[string]bool{}}
}

func (p *Printer) param(param *types.Param) *types.Param {
	if named := p.names[param]; named != nil {
		return named
	}
	name := param.Name
	for i := 0; name == "" || p.taken[name]; i++ {
		name = types.Letters(i)
	}
	p.taken[name] = true
	named := &types.Param{Name: name}
	p.names[param] = named
	return named
}

func (p *Printer) typ(ty types.Type) string {
	return show(types.Map(ty, func(leaf types.Type) types.Type {
		if param, ok := leaf.(*types.Param); ok {
			return p.param(param)
		}
		return leaf
	}))[0]
}

// Types returns types as they stand after a name, such as [Int, List a], or "".
func (p *Printer) Types(tys []types.Type) string {
	if len(tys) == 0 {
		return ""
	}
	parts := make([]string, len(tys))
	for i, ty := range tys {
		parts[i] = p.typ(ty)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// Evidence returns evidence as it stands after that, such as {Show Int}, or "".
func (p *Printer) Evidence(evidence []Evidence) string {
	if len(evidence) == 0 {
		return ""
	}
	parts := make([]string, len(evidence))
	for i, e := range evidence {
		switch e := e.(type) {
		case *ByImpl:
			parts[i] = fmt.Sprintf("%s %s%s%s", e.Impl.Trait.Name, e.Impl.Target, p.Types(e.Types), p.Evidence(e.Needs))
		case Given:
			parts[i] = e.Trait.Name + " " + p.param(e.Param).Name
		case Number:
			parts[i] = "Num " + e.Type.Name
		case NoValue:
			parts[i] = e.Trait.Name + " _"
		default:
			parts[i] = fmt.Sprintf("%T", e)
		}
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

// Scheme returns the parameters and constraints of a type, such as [a] (Show a), or "".
func (p *Printer) Scheme(s types.Scheme) string {
	out := ""
	if len(s.Params) > 0 {
		names := make([]string, len(s.Params))
		for i, param := range s.Params {
			names[i] = p.param(param).Name
		}
		out += " [" + strings.Join(names, ", ") + "]"
	}
	if len(s.Constraints) > 0 {
		parts := make([]string, len(s.Constraints))
		for i, c := range s.Constraints {
			parts[i] = c.Trait.Name + " " + p.param(c.Param).Name
		}
		out += " (" + strings.Join(parts, ", ") + ")"
	}
	return out
}

func (p *Printer) binding(b *Binding, prefix string) string {
	perUse := ""
	if b.PerUse {
		perUse = " per use"
	}
	return fmt.Sprintf("%s%s%s : %s =%s\n%s", prefix, b.Sym.Name, p.Scheme(b.Scheme), p.typ(b.Scheme.Ty), perUse, indent(p.expr(b.Body)))
}

func indent(text string) string { return "    " + strings.ReplaceAll(text, "\n", "\n    ") }

func (p *Printer) exprs(exprs []Expr) string {
	parts := make([]string, len(exprs))
	for i, e := range exprs {
		parts[i] = p.expr(e)
	}
	return strings.Join(parts, ", ")
}

// atom returns an expression as a part of another one.
func (p *Printer) atom(expr Expr) string {
	switch expr.(type) {
	case *App, *Lambda, *Let, *If, *Match, *Binary, *Negate, *Assert:
		return "(" + p.expr(expr) + ")"
	}
	return p.expr(expr)
}

func (p *Printer) expr(expr Expr) string {
	switch e := expr.(type) {
	case *Int:
		return fmt.Sprint(e.Value)
	case *Float:
		return fmt.Sprintf("%g:Float", e.Value)
	case *String:
		return fmt.Sprintf("%q", e.Value)
	case *Bool:
		return fmt.Sprint(e.Value)
	case *Unit:
		return "()"
	case *Var:
		return e.Sym.Name + p.Types(e.Types) + p.Evidence(e.Evidence)
	case *Lambda:
		return "\\" + e.Param.Name + " -> " + p.expr(e.Body)
	case *App:
		if e.Pipe {
			return p.atom(e.Arg) + " |> " + p.atom(e.Func)
		}
		if f, ok := e.Func.(*App); ok && !f.Pipe {
			return p.expr(e.Func) + " " + p.atom(e.Arg)
		}
		return p.atom(e.Func) + " " + p.atom(e.Arg)
	case *Let:
		keyword := "let "
		if e.Group.Recursive {
			keyword = "let rec "
		}
		out := ""
		for i, b := range e.Group.Bindings {
			if i > 0 {
				keyword = "and "
			}
			out += p.binding(b, keyword) + "\n"
		}
		return out + "in " + p.expr(e.Body)
	case *If:
		return fmt.Sprintf("if %s then %s else %s", p.expr(e.Cond), p.atom(e.Then), p.atom(e.Else))
	case *Match:
		out := "match " + p.expr(e.Scrutinee)
		for _, arm := range e.Arms {
			out += "\n" + indent("when "+p.pattern(arm.Pat)+" -> "+p.expr(arm.Body))
		}
		return out
	case *Binary:
		evidence := ""
		if e.Evidence != nil {
			evidence = p.Evidence([]Evidence{e.Evidence})
		}
		if e.NaNLast {
			evidence += "{NaN last}"
		}
		return fmt.Sprintf("%s %s%s %s", p.atom(e.Left), ast.BinopSym[e.Op], evidence, p.atom(e.Right))
	case *Negate:
		return "-" + p.Evidence([]Evidence{e.Evidence}) + p.atom(e.Expr)
	case *List:
		return "[" + p.exprs(e.Items) + "]"
	case *Tuple:
		return "(" + p.exprs(e.Items) + ")"
	case *Record:
		parts := make([]string, len(e.Fields))
		for i, f := range e.Fields {
			parts[i] = f.Name + " = " + p.expr(f.Value)
		}
		return fmt.Sprintf("%s { %s }", p.typ(e.Ty), strings.Join(parts, ", "))
	case *Access:
		return p.atom(e.Record) + "." + e.Field
	case *Update:
		parts := make([]string, len(e.Changes))
		for i, c := range e.Changes {
			for _, part := range c.Path {
				parts[i] += "." + part.Field
			}
			parts[i] += " = " + p.expr(c.Value)
		}
		return fmt.Sprintf("{ %s | %s }", p.expr(e.Record), strings.Join(parts, ", "))
	case *Interp:
		parts := make([]string, len(e.Parts))
		for i, part := range e.Parts {
			if parts[i] = p.expr(part); e.Shows[i] != nil {
				parts[i] += " " + p.Evidence(e.Shows[i:i+1])
			}
		}
		return "interp(" + strings.Join(parts, ", ") + ")"
	case *Assert:
		if e.Show != nil {
			return "assert " + p.atom(e.Expr) + " " + p.Evidence([]Evidence{e.Show})
		}
		return "assert " + p.atom(e.Expr)
	case *Position:
		return "position(" + p.expr(e.Value) + ")"
	case *SameCtor:
		return "sameCtor(" + p.expr(e.Left) + ", " + p.expr(e.Right) + ")"
	}
	return fmt.Sprintf("<%T>", expr)
}

func (p *Printer) pattern(pat Pattern) string {
	all := func(pats []Pattern) []string {
		parts := make([]string, len(pats))
		for i, sub := range pats {
			parts[i] = p.pattern(sub)
		}
		return parts
	}
	switch q := pat.(type) {
	case *PWild:
		return "_"
	case *PVar:
		return q.Sym.Name
	case *PInt:
		return fmt.Sprint(q.Value)
	case *PFloat:
		return fmt.Sprint(q.Value)
	case *PString:
		return fmt.Sprintf("%q", q.Value)
	case *PBool:
		return fmt.Sprint(q.Value)
	case *PUnit:
		return "()"
	case *PNil:
		return "[]"
	case *PCons:
		return "[" + p.pattern(q.Head) + "|" + p.pattern(q.Tail) + "]"
	case *PTuple:
		return "(" + strings.Join(all(q.Items), ", ") + ")"
	case *PCtor:
		if len(q.Args) == 0 {
			return q.Sym.Name
		}
		return "(" + q.Sym.Name + " " + strings.Join(all(q.Args), " ") + ")"
	case *PRecord:
		parts := make([]string, len(q.Fields))
		for i, f := range q.Fields {
			parts[i] = f.Name + " = " + p.pattern(f.Pat)
		}
		return fmt.Sprintf("{ %s }", strings.Join(parts, ", "))
	case *POr:
		return "(" + strings.Join(all(q.Alts), " | ") + ")"
	}
	return fmt.Sprintf("<%T>", pat)
}

// String returns definitions as text, see Binding.String.
func (g *Group) String() string {
	out := ""
	for i, b := range g.Bindings {
		keyword := "let "
		if g.Recursive {
			keyword = "let rec "
		}
		if i > 0 {
			keyword = "\nand "
		}
		out += NewPrinter().binding(b, keyword)
	}
	return out
}
