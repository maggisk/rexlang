package typechecker

import (
	"slices"
	"strconv"
	"strings"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/types"
)

// This file finds values that no arm of a match handles, and arms that never
// get a value. The algorithm is the one of Luc Maranget, "Warnings for pattern
// matching" (2007).

// shape is what a pattern matches: values made with a constructor from
// arguments that match, or any value if ctor is nil. If it has alternatives, it
// matches what one of them does, and has no ctor.
type shape struct {
	ctor *Ctor
	args []shape
	alts []shape
	at   []ast.Pattern // the alternatives in the source
}

// The values of built-in types, seen as if constructors made them. Only the
// number of arguments matters here, not their types.
var (
	trueCtor, falseCtor = twoCtors("true", 0, "false", 0)
	nilCtor, consCtor   = twoCtors("[]", 0, "::", 2)
	unitCtor            = onlyCtor("()", 0)
)

func twoCtors(name1 string, args1 int, name2 string, args2 int) (*Ctor, *Ctor) {
	t := &TypeInfo{}
	first := &Ctor{Name: name1, Type: t, Args: make([]types.Type, args1)}
	second := &Ctor{Name: name2, Type: t, Args: make([]types.Type, args2)}
	t.Ctors = []*Ctor{first, second}
	return first, second
}

func onlyCtor(name string, args int) *Ctor {
	c := &Ctor{Name: name, Type: &TypeInfo{}, Args: make([]types.Type, args)}
	c.Type.Ctors = []*Ctor{c}
	return c
}

const tupleName = "(,)"

func tupleCtor(size int) *Ctor { return onlyCtor(tupleName, size) }

// siblings returns all constructors of the type that this one belongs to, or
// nil if there are too many to list.
func (c *Ctor) siblings() []*Ctor {
	if c.Type == nil {
		return nil
	}
	return c.Type.Ctors
}

// A row is the shapes that one arm has for a list of values. A match starts
// with rows of one shape. Looking inside a constructor replaces its shape by
// those of its arguments.
type row []shape

// apart returns rows that match the same, in which the first shape has no
// alternatives: each has a row of its own.
func apart(rows []row) []row {
	if !slices.ContainsFunc(rows, func(r row) bool { return r[0].alts != nil }) {
		return rows
	}
	var out []row
	for _, r := range rows {
		if r[0].alts == nil {
			out = append(out, r)
			continue
		}
		for _, alt := range r[0].alts {
			out = append(out, apart([]row{append(row{alt}, r[1:]...)})...)
		}
	}
	return out
}

// specialize returns the rows that can match a value made with ctor, with the
// first shape replaced by those of the constructor's arguments.
func specialize(rows []row, ctor *Ctor) []row {
	var out []row
	for _, r := range rows {
		first, rest := r[0], r[1:]
		if first.ctor != nil && first.ctor.Name != ctor.Name {
			continue
		}
		args := first.args
		if first.ctor == nil {
			args = make([]shape, len(ctor.Args))
		}
		out = append(out, append(append(make(row, 0, len(args)+len(rest)), args...), rest...))
	}
	return out
}

// others returns the rows that match whatever the first value is, without it.
func others(rows []row) []row {
	var out []row
	for _, r := range rows {
		if r[0].ctor == nil {
			out = append(out, r[1:])
		}
	}
	return out
}

// constructors returns the constructors in the first column, without repeats.
func constructors(rows []row) []*Ctor {
	var out []*Ctor
	seen := map[string]bool{}
	for _, r := range rows {
		if c := r[0].ctor; c != nil && !seen[c.Name] {
			seen[c.Name] = true
			out = append(out, c)
		}
	}
	return out
}

// complete reports whether the given constructors are all that their type has.
func complete(given []*Ctor) bool {
	return len(given) > 0 && len(given) == len(given[0].siblings())
}

// maxExamples limits how many missing patterns an error shows.
const maxExamples = 4

// uncovered returns examples of lists of n values that no row matches. It stops
// when it has more than maxExamples.
func uncovered(rows []row, n int) []row {
	if n == 0 {
		if len(rows) == 0 {
			return []row{{}}
		}
		return nil
	}
	rows = apart(rows)
	given := constructors(rows)
	var rest []row // for values made with none of the given constructors
	if !complete(given) {
		if rest = uncovered(others(rows), n-1); len(rest) == 0 {
			return nil
		}
	}
	if len(given) == 0 {
		return withFirst(shape{}, rest)
	}
	candidates := given[0].siblings()
	if candidates == nil {
		candidates = append([]*Ctor{otherLiteral(given)}, given...)
	}
	isGiven := map[string]bool{}
	for _, c := range given {
		isGiven[c.Name] = true
	}
	var out []row
	for _, c := range candidates {
		args := len(c.Args)
		if isGiven[c.Name] {
			for _, r := range uncovered(specialize(rows, c), args+n-1) {
				out = append(out, append(row{{ctor: c, args: r[:args]}}, r[args:]...))
			}
		} else {
			out = append(out, withFirst(shape{ctor: c, args: make([]shape, args)}, rest)...)
		}
		if len(out) > maxExamples {
			return out[:maxExamples+1]
		}
	}
	return out
}

// otherLiteral returns a literal of the same type that is not among the given
// ones.
func otherLiteral(given []*Ctor) *Ctor {
	text := strconv.Itoa
	switch name := given[0].Name; {
	case name[0] == '"':
		text = func(i int) string {
			if i == 0 {
				return `""`
			}
			return strconv.Quote(types.Letters(i - 1))
		}
	case strings.ContainsAny(name, ".e"):
		text = func(i int) string { return strconv.Itoa(i) + ".0" }
	}
	for i := 0; ; i++ {
		c := &Ctor{Name: text(i)}
		if !slices.ContainsFunc(given, func(g *Ctor) bool { return g.Name == c.Name }) {
			return c
		}
	}
}

// withFirst puts a shape in front of each row.
func withFirst(first shape, rows []row) []row {
	out := make([]row, len(rows))
	for i, r := range rows {
		out[i] = append(row{first}, r...)
	}
	return out
}

// useful reports whether some list of values matches r but none of the rows.
func useful(rows []row, r row) bool {
	if len(r) == 0 {
		return len(rows) == 0
	}
	if r[0].alts != nil {
		return slices.ContainsFunc(apart([]row{r}), func(r row) bool { return useful(rows, r) })
	}
	rows = apart(rows)
	if c := r[0].ctor; c != nil {
		return useful(specialize(rows, c), specialize([]row{r}, c)[0])
	}
	given := constructors(rows)
	if complete(given) {
		for _, c := range given[0].siblings() {
			if useful(specialize(rows, c), specialize([]row{r}, c)[0]) {
				return true
			}
		}
		return false
	}
	return useful(others(rows), r[1:])
}

func asRows(shapes []shape) []row {
	rows := make([]row, len(shapes))
	for i, s := range shapes {
		rows[i] = row{s}
	}
	return rows
}

// missingPatterns returns patterns for values that the arms of a match do not
// handle, or nil if they handle all.
func missingPatterns(arms []shape, code *types.Code) []string {
	var out []string
	for _, r := range uncovered(asRows(arms), 1) {
		out = append(out, r[0].pattern(code))
	}
	return out
}

// unreachablePatterns returns the arms that cannot get a value, because the
// ones above them match it first.
func unreachablePatterns(arms []shape) []int {
	var out []int
	rows := asRows(arms)
	for i := range rows {
		if i > 0 && !useful(rows[:i], rows[i]) {
			out = append(out, i)
		}
	}
	return out
}

// unreachableAlternatives returns the alternatives in one arm of a match that
// cannot get a value, because an arm above it or an alternative before them
// matches it first. The arm as a whole can get some.
func unreachableAlternatives(arms []shape, arm int) []ast.Pattern {
	var out []ast.Pattern
	// look goes through a part of the arm. before has what is tried earlier than
	// that part, and whole returns the arm with something else in place of it
	var look func(part shape, before []row, whole func(shape) shape)
	look = func(part shape, before []row, whole func(shape) shape) {
		for i, alt := range part.alts {
			before := slices.Clone(before)
			if i > 0 {
				before = append(before, row{whole(shape{alts: part.alts[:i]})})
			}
			if !useful(before, row{whole(alt)}) {
				out = append(out, part.at[i])
			} else {
				look(alt, before, whole)
			}
		}
		for i, arg := range part.args {
			look(arg, before, func(s shape) shape {
				args := slices.Clone(part.args)
				args[i] = s
				return whole(shape{ctor: part.ctor, args: args})
			})
		}
	}
	look(arms[arm], asRows(arms[:arm]), func(s shape) shape { return s })
	return out
}

// pattern returns the shape the way that a module would write it.
func (s shape) pattern(code *types.Code) string {
	if s.ctor == nil {
		return "_"
	}
	name := s.ctor.Name
	if s.ctor.sym != nil {
		name = code.Name(s.ctor.sym)
	}
	switch {
	case s.ctor == consCtor:
		return s.listPattern(code)
	case s.ctor.Name == tupleName:
		parts := make([]string, len(s.args))
		for i, a := range s.args {
			parts[i] = a.pattern(code)
		}
		return "(" + strings.Join(parts, ", ") + ")"
	case s.ctor.Fields != nil:
		var fields []string
		for i, a := range s.args {
			if a.ctor != nil {
				fields = append(fields, s.ctor.Fields[i]+" = "+a.pattern(code))
			}
		}
		if len(fields) == 0 {
			return "_"
		}
		return name + " { " + strings.Join(fields, ", ") + " }"
	}
	out := name
	for _, a := range s.args {
		if text := a.atom(code); text[0] == '-' {
			out += " (" + text + ")"
		} else {
			out += " " + text
		}
	}
	return out
}

// atom returns the shape as a pattern that can be an argument of a
// constructor or an element of a list.
func (s shape) atom(code *types.Code) string {
	out := s.pattern(code)
	if strings.Contains(out, " ") && out[0] != '(' && out[0] != '[' && out[0] != '"' {
		return "(" + out + ")"
	}
	return out
}

// listPattern prints a list pattern: [a, b] or [a, b|_].
func (s shape) listPattern(code *types.Code) string {
	if s.args[0].ctor == nil && s.args[1].ctor == nil {
		return "[h|t]"
	}
	var items []string
	for s.ctor == consCtor {
		items = append(items, s.args[0].atom(code))
		s = s.args[1]
	}
	out := "[" + strings.Join(items, ", ")
	if s.ctor == nil {
		out += "|_"
	}
	return out + "]"
}
