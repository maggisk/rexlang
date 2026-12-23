// Package diag defines errors and warnings about a program as data. Every
// command reports them, and only the command decides how they look.
package diag

import (
	"errors"
	"fmt"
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
	File     string // what to call the file, or ""
	Path     string // where the file is, or "" if it is part of the compiler
	Source   string // the text of that line
	Todo     bool   // a todo is left. Commands that make a finished program reject it
	NotHere  bool   // it needs a module, a name or an external that this target does not have, and the other one can have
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

// Of returns an error as a Diagnostic.
func Of(err error) *Diagnostic {
	var d *Diagnostic
	if errors.As(err, &d) {
		return d
	}
	return &Diagnostic{Kind: "Error", Msg: err.Error()}
}

// AtLine adds a line to an error that has none.
func AtLine(err error, line int) error {
	if d, ok := err.(*Diagnostic); ok && d.Line == 0 && d.File == "" {
		d.Line = line
	}
	return err
}
