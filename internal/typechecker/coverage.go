package typechecker

import (
	"strings"

	"github.com/maggisk/rexlang/internal/types"
)

// This file finds values that no arm of a match handles, and arms that never
// get a value. The algorithm is the one of Luc Maranget, "Warnings for pattern
// matching" (2007).

// shape is what a pattern matches: values made with a constructor from
// arguments that match, or any value if ctor is nil.
type shape struct {
	ctor *Ctor
	args []shape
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

// absent returns the constructors of a type that are not among the given ones.
// complete is true if there are none.
func absent(given []*Ctor) (missing []*Ctor, complete bool) {
	if len(given) == 0 || given[0].siblings() == nil {
		return nil, false
	}
	seen := map[string]bool{}
	for _, c := range given {
		seen[c.Name] = true
	}
	for _, c := range given[0].siblings() {
		if !seen[c.Name] {
			missing = append(missing, c)
		}
	}
	return missing, len(missing) == 0
}

// maxExamples limits how many missing patterns an error shows.
const maxExamples = 4

// uncovered returns examples of lists of n values that no row matches.
func uncovered(rows []row, n int) []row {
	if n == 0 {
		if len(rows) == 0 {
			return []row{{}}
		}
		return nil
	}
	given := constructors(rows)
	missing, complete := absent(given)
	if !complete {
		rest := uncovered(others(rows), n-1)
		firsts := []shape{{}}
		if len(missing) > 0 {
			firsts = nil
			for _, c := range missing {
				firsts = append(firsts, shape{ctor: c, args: make([]shape, len(c.Args))})
			}
		}
		var out []row
		for _, r := range rest {
			for _, first := range firsts {
				if len(out) == maxExamples+1 {
					return out
				}
				out = append(out, append(row{first}, r...))
			}
		}
		return out
	}
	var out []row
	for _, c := range given[0].siblings() {
		args := len(c.Args)
		for _, r := range uncovered(specialize(rows, c), args+n-1) {
			out = append(out, append(row{{ctor: c, args: r[:args]}}, r[args:]...))
		}
		if len(out) > maxExamples {
			return out
		}
	}
	return out
}

// useful reports whether some list of values matches r but none of the rows.
func useful(rows []row, r row) bool {
	if len(r) == 0 {
		return len(rows) == 0
	}
	if c := r[0].ctor; c != nil {
		return useful(specialize(rows, c), specialize([]row{r}, c)[0])
	}
	given := constructors(rows)
	if _, complete := absent(given); complete {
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
func missingPatterns(arms []shape) []string {
	var out []string
	for _, r := range uncovered(asRows(arms), 1) {
		out = append(out, r[0].String())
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

// String returns the shape as a pattern.
func (s shape) String() string {
	if s.ctor == nil {
		return "_"
	}
	args := make([]string, len(s.args))
	for i, a := range s.args {
		args[i] = a.String()
	}
	switch {
	case s.ctor == consCtor:
		return s.listString()
	case s.ctor.Name == tupleName:
		return "(" + strings.Join(args, ", ") + ")"
	case s.ctor.Fields != nil:
		var fields []string
		for i, a := range s.args {
			if a.ctor != nil {
				fields = append(fields, s.ctor.Fields[i]+" = "+args[i])
			}
		}
		if len(fields) == 0 {
			return "_"
		}
		return s.ctor.Name + " { " + strings.Join(fields, ", ") + " }"
	}
	out := s.ctor.Name
	for i, a := range s.args {
		if len(a.args) > 0 && a.ctor != consCtor && a.ctor.Name != tupleName && args[i] != "_" {
			args[i] = "(" + args[i] + ")"
		}
		out += " " + args[i]
	}
	return out
}

// listString prints a list pattern: [a, b] or [a, b|_].
func (s shape) listString() string {
	if s.args[0].ctor == nil && s.args[1].ctor == nil {
		return "[h|t]"
	}
	var items []string
	for s.ctor == consCtor {
		items = append(items, s.args[0].String())
		s = s.args[1]
	}
	out := "[" + strings.Join(items, ", ")
	if s.ctor == nil {
		out += "|_"
	}
	return out + "]"
}
