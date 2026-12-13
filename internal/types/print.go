package types

import (
	"fmt"
	"sort"
	"strings"

	"github.com/maggisk/rexlang/internal/symbol"
)

// GeneratedName returns the name of a type variable that has none in the
// source. No name in the source starts with a quote.
func GeneratedName(id int) string {
	return fmt.Sprintf("'%d", id)
}

// Names says what names mean in a module.
type Names interface {
	// Meaning returns what a name stands for at the top of the module, or nil.
	Meaning(kind symbol.Kind, name string) *symbol.Symbol
	// Alias returns what the module can call something through the name that it
	// gives another module, such as A.Msg, or "".
	Alias(s *symbol.Symbol) string
	// Import returns how the module can get a name for something, or false. The
	// name of a module in it is none of those that are taken.
	Import(s *symbol.Symbol, taken map[string]bool) (Import, bool)
}

// Printer prints types for somebody who reads or writes a certain module. What
// has the same name as something else there is printed with its module. In can be
// nil, and then only names that occur together matter.
type Printer struct{ In Names }

// TypeToString prints a type the way it is written in Rex. Variables without a
// name in the source are called a, b, c...
func TypeToString(ty Type) string { return Printer{}.Type(ty) }

// SchemeToString prints a type with what it needs of its variables, such as
// "Ord a => [a] -> [a]".
func SchemeToString(s Scheme) string { return Printer{}.Scheme(s) }

// Type prints a type for a message.
func (o Printer) Type(ty Type) string { return o.Types(ty)[0] }

// Types prints several types for a message. A variable that occurs in more than
// one of them has the same name in each. If two different types have the same
// name, both are printed with their module.
func (o Printer) Types(tys ...Type) []string {
	p := newPrinter(o.In, tys...)
	out := make([]string, len(tys))
	for i, ty := range tys {
		out[i] = p.print(ty, 0)
	}
	return out
}

// Symbols does the same for the names of types or traits alone.
func (o Printer) Symbols(symbols ...*symbol.Symbol) []string {
	p := newPrinter(o.In)
	for _, s := range symbols {
		p.meet(s)
	}
	out := make([]string, len(symbols))
	for i, s := range symbols {
		out[i] = p.con(s)
	}
	return out
}

// Scheme prints a type with what it needs of its variables. It uses the names
// that the module has for what is in it. For code that somebody is going to write,
// see Code.
func (o Printer) Scheme(s Scheme) string { return o.Schemes(s)[0] }

// Schemes does that for several types that are shown together, so that one name
// never stands for two types.
func (o Printer) Schemes(schemes ...Scheme) []string {
	cons := map[string]*symbol.Symbol{}
	printers := make([]*printer, len(schemes))
	for i, s := range schemes {
		p := newPrinter(o.In)
		p.cons, p.written = cons, true
		p.collect(s.Ty)
		for _, c := range s.Constraints {
			p.meet(c.Trait)
		}
		printers[i] = p
	}
	out := make([]string, len(schemes))
	for i, s := range schemes {
		out[i] = printers[i].scheme(s)
	}
	return out
}

func (p *printer) scheme(s Scheme) string {
	ty := p.print(s.Ty, 0)
	if len(s.Constraints) == 0 {
		return ty
	}
	constraints := append([]Constraint(nil), s.Constraints...)
	sort.SliceStable(constraints, func(i, j int) bool {
		a, b := constraints[i], constraints[j]
		if a.Var != b.Var {
			return p.order(a.Var) < p.order(b.Var)
		}
		return a.Trait.Qualified() < b.Trait.Qualified()
	})
	parts := make([]string, len(constraints))
	for i, c := range constraints {
		parts[i] = p.con(c.Trait) + " " + p.name(TVar{Name: c.Var})
	}
	if len(parts) == 1 {
		return parts[0] + " => " + ty
	}
	return "(" + strings.Join(parts, ", ") + ") => " + ty
}

type printer struct {
	taken map[string]bool
	names map[any]string // by the name of a TVar or by *Var
	seen  []any
	// The types and traits by name, or nil for a name that several have
	cons map[string]*symbol.Symbol
	in   Names // or nil
	// The result is for the source of the module. There a name can only mean one
	// thing, so it does not need its module because of another one next to it.
	written bool
	code    *Code // gives the names instead, or nil
}

func newPrinter(in Names, tys ...Type) *printer {
	p := &printer{in: in, taken: map[string]bool{}, names: map[any]string{}, cons: map[string]*symbol.Symbol{}}
	for _, ty := range tys {
		p.collect(ty)
	}
	return p
}

// collect notes the names in a type that is going to be printed.
func (p *printer) collect(ty Type) {
	switch t := Prune(ty).(type) {
	case TVar:
		if !strings.HasPrefix(t.Name, "'") {
			p.taken[t.Name] = true
		}
	case *Var:
		if t.Rigid != "" {
			p.taken[t.Rigid] = true
		}
	case TCon:
		p.meet(t.Sym)
		for _, arg := range t.Args {
			p.collect(arg)
		}
	}
}

// meet notes that a type or trait is going to be printed.
func (p *printer) meet(s *symbol.Symbol) {
	if s == symbol.Fun || s == symbol.Tuple {
		return // these are never printed by name
	}
	if other, seen := p.cons[s.Name]; seen && other != s {
		p.cons[s.Name] = nil
	} else {
		p.cons[s.Name] = s
	}
}

// con returns what to call a type or trait.
func (p *printer) con(s *symbol.Symbol) string {
	if p.code != nil {
		return p.code.Name(s)
	}
	var meaning *symbol.Symbol
	if p.in != nil {
		meaning = p.in.Meaning(s.Kind, s.Name)
	}
	if p.written && p.in != nil {
		if meaning == s {
			return s.Name
		}
		if alias := p.in.Alias(s); alias != "" {
			return alias
		}
	}
	if p.cons[s.Name] == s && (meaning == nil || meaning == s) {
		return s.Name
	}
	if s.Module == nil && meaning != nil && meaning != s {
		return "built-in " + s.Name
	}
	return s.Qualified()
}

// name returns what to call a type variable.
func (p *printer) name(ty Type) string {
	var key any
	var given string
	switch t := ty.(type) {
	case TVar:
		key = t.Name
		if !strings.HasPrefix(t.Name, "'") {
			given = t.Name
		}
	case *Var:
		key, given = t, t.Rigid
	}
	if name, ok := p.names[key]; ok {
		return name
	}
	p.seen = append(p.seen, key)
	if given == "" {
		for i := 0; given == "" || p.taken[given]; i++ {
			given = Letters(i)
		}
		p.taken[given] = true
	}
	p.names[key] = given
	return given
}

// Letters returns a name for a type variable: a, b, ... z, a1, b1, ...
func Letters(i int) string {
	s := string(rune('a' + i%26))
	if i >= 26 {
		s += fmt.Sprint(i / 26)
	}
	return s
}

// order returns where a named variable first occurred.
func (p *printer) order(name string) int {
	for i, key := range p.seen {
		if key == name {
			return i
		}
	}
	return len(p.seen)
}

// How tightly the surroundings of a type bind.
const (
	asArgument = iota + 1 // left of an arrow
	inType                // argument of a type such as Maybe
)

func (p *printer) print(ty Type, context int) string {
	con, ok := Prune(ty).(TCon)
	if !ok {
		return p.name(Prune(ty))
	}
	parenthesize := func(s string, needed bool) string {
		if needed {
			return "(" + s + ")"
		}
		return s
	}
	switch {
	case con.Sym == symbol.Fun && len(con.Args) == 2:
		arg := p.print(con.Args[0], asArgument)
		return parenthesize(arg+" -> "+p.print(con.Args[1], 0), context >= asArgument)
	case con.Sym == symbol.Unit:
		return "()"
	case con.Sym == symbol.List && len(con.Args) == 1:
		return "[" + p.print(con.Args[0], 0) + "]"
	case con.Sym == symbol.Tuple:
		parts := make([]string, len(con.Args))
		for i, arg := range con.Args {
			parts[i] = p.print(arg, 0)
		}
		return "(" + strings.Join(parts, ", ") + ")"
	}
	s := p.con(con.Sym)
	if len(con.Args) == 0 {
		return s
	}
	for _, arg := range con.Args {
		s += " " + p.print(arg, inType)
	}
	return parenthesize(s, context == inType)
}
