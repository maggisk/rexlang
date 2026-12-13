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

// TypeToString prints a type the way it is written in Rex. Variables without a
// name in the source are called a, b, c...
func TypeToString(ty Type) string {
	return Strings(ty)[0]
}

// Strings prints several types. A variable that occurs in more than one of them
// has the same name in each. If two different types have the same name, it says
// which module each is from.
func Strings(tys ...Type) []string {
	p := newPrinter(tys...)
	out := make([]string, len(tys))
	for i, ty := range tys {
		out[i] = p.print(ty, 0)
	}
	return out
}

// SchemeToString prints a type with what it needs of its variables, such as
// "Ord a => [a] -> [a]".
func SchemeToString(s Scheme) string {
	p := newPrinter(s.Ty)
	for _, c := range s.Constraints {
		p.meet(c.Trait)
	}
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
}

func newPrinter(tys ...Type) *printer {
	p := &printer{taken: map[string]bool{}, names: map[any]string{}, cons: map[string]*symbol.Symbol{}}
	var collect func(ty Type)
	collect = func(ty Type) {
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
				collect(arg)
			}
		}
	}
	for _, ty := range tys {
		collect(ty)
	}
	return p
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
	if p.cons[s.Name] == s {
		return s.Name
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
