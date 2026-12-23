// Package diag defines errors and warnings about a program as data. Every
// command reports them, and only the command decides how they look.
package diag

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// Severity says how bad something is.
type Severity int

const (
	Error   Severity = iota // the program cannot be compiled
	Warning                 // it can, but this looks like a mistake
)

// Span is a piece of the source: from a line and column up to another, which is
// right after it. Lines are those of a module, so they say the file too. Both start
// at 1, and columns count characters. It is the zero Span if unknown. There is one
// in every node of a program, so it is small.
type Span struct {
	Line, Col       int32
	EndLine, EndCol int32
}

// To returns the piece from the start of one span to the end of another.
func (s Span) To(end Span) Span {
	return Span{Line: s.Line, Col: s.Col, EndLine: end.EndLine, EndCol: end.EndCol}
}

// Diagnostic says what is wrong with a program, and where.
type Diagnostic struct {
	Severity Severity
	Kind     string // what went wrong, such as "Type error"
	Msg      string
	Line     int    // starts at 1, or 0 if unknown
	At       Span   // what exactly is wrong, which can start before that line or end after it, or the zero Span if unknown
	File     string // what to call the file, or ""
	Path     string // where the file is, or "" if it is part of the compiler
	Source   string // the text of that line
	Todo     bool   // a todo is left. Commands that make a finished program reject it
	NotHere  bool   // it needs a module, a name or an external that this target does not have, and the other one can have

	settled bool // At is final, also if it is unknown
}

func (d *Diagnostic) Error() string {
	if d.Line > 0 {
		return fmt.Sprintf("line %d: %s", d.Line, d.Msg)
	}
	return d.Msg
}

// Errorf returns an error at a line.
func Errorf(kind string, line int, format string, args ...any) *Diagnostic {
	return &Diagnostic{Kind: kind, Line: line, Msg: fmt.Sprintf(format, args...)}
}

// Errors is several errors, which have nothing to do with each other, in the order in which to show them. There is
// always one.
type Errors []*Diagnostic

func (e Errors) Error() string { return e[0].Error() }

// As makes Of return the first one.
func (e Errors) As(target any) bool {
	d, ok := target.(**Diagnostic)
	if ok {
		*d = e[0]
	}
	return ok
}

// Together returns errors as one, or nil if there are none.
func Together(errs []*Diagnostic) error {
	switch len(errs) {
	case 0:
		return nil
	case 1:
		return errs[0]
	}
	return Errors(errs)
}

// All returns the errors that an error consists of.
func All(err error) []*Diagnostic {
	var several Errors
	if errors.As(err, &several) {
		return several
	}
	return []*Diagnostic{Of(err)}
}

// InOrder sorts the errors of a module by line, and leaves out what is there twice.
func InOrder(errs []*Diagnostic) []*Diagnostic {
	slices.SortStableFunc(errs, func(a, b *Diagnostic) int { return a.Line - b.Line })
	var out []*Diagnostic
	for _, d := range errs {
		if !slices.ContainsFunc(out, func(o *Diagnostic) bool { return o.Line == d.Line && o.Msg == d.Msg }) {
			out = append(out, d)
		}
	}
	return out
}

// Of returns an error as a Diagnostic. Of several, it returns the first.
func Of(err error) *Diagnostic {
	var d *Diagnostic
	if errors.As(err, &d) {
		return d
	}
	return &Diagnostic{Kind: "Error", Msg: err.Error()}
}

// AtLine adds a line to an error that has none.
func AtLine(err error, line int) error { return At(err, line, Span{}) }

// At adds a place to an error that has none: a line, and what exactly is wrong there. That is what was looked at when
// the error came up, so the first place counts, and larger ones around it do not. An error that is about another line
// has no exact place.
func At(err error, line int, at Span) error {
	d, ok := err.(*Diagnostic)
	if !ok || d.File != "" {
		return err
	}
	if d.Line == 0 {
		d.Line = line
	}
	if at != (Span{}) && !d.settled {
		d.settled = true
		if d.Line == line {
			d.At = at
		}
	}
	return err
}

// Marked returns which characters of the source line are wrong, from one up to another. If that is not known, it is
// a name in the message, or else all of the line.
func (d *Diagnostic) Marked() (from, to int) {
	line := []rune(d.Source)
	start, end := 0, len(line)
	for start < end && unicode.IsSpace(line[start]) {
		start++
	}
	for end > start && unicode.IsSpace(line[end-1]) {
		end--
	}
	n := int32(d.Line)
	if at := d.At; at.Line == 0 || n < at.Line || n > at.EndLine {
		if from, to, ok := findName(line, d.Msg); ok {
			return from, to
		}
		return start, end
	}
	from, to = start, end
	if d.At.Line == n {
		from = min(int(d.At.Col)-1, end)
	}
	if d.At.EndLine == n {
		to = min(int(d.At.EndCol)-1, end)
	}
	if to <= from { // the end of a line
		from = max(min(from, end-1), 0)
		to = from + 1
	}
	return from, min(to, len(line))
}

// findName finds the first name of those that a message has in quotes and that are in a line.
func findName(line []rune, msg string) (from, to int, ok bool) {
	part := func(r rune) bool { return r == '_' || r == '.' || unicode.IsLetter(r) || unicode.IsDigit(r) }
	quoted := strings.Split(msg, "'")
	for i := 1; i < len(quoted)-1; i += 2 {
		name := []rune(quoted[i])
		if len(name) == 0 {
			continue
		}
		for from := 0; from+len(name) <= len(line); from++ {
			to := from + len(name)
			if slices.Equal(line[from:to], name) && (from == 0 || !part(line[from-1])) && (to == len(line) || !part(line[to])) {
				return from, to, true
			}
		}
	}
	return 0, 0, false
}
