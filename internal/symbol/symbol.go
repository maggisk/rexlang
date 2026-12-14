// Package symbol gives everything in a program that has a name an identity.
//
// A name in the source is text, and the same text can mean different things in
// different places. A Symbol is the thing itself: two names mean the same thing
// if and only if they resolve to the same *Symbol. After package resolve has run,
// nothing in the compiler compares names any more.
package symbol

import (
	"strings"

	"github.com/maggisk/rexlang/internal/diag"
)

// Module identifies a module of a program. There is one *Module for each.
type Module struct {
	// Package is Std for the standard library, the name that a package has in
	// its rex.toml, or "" for files that belong to no package.
	Package string
	// Path is what the module is called in its package, such as Http.Server.
	Path string
	// Own says that the module belongs to the project that is being compiled.
	Own bool
}

// StdPackage is the package of the standard library.
const StdPackage = "Std"

// PreludePath is the module of the standard library that every other module can
// use without importing it.
const PreludePath = "Prelude"

// String returns how the project that is being compiled imports the module.
func (m *Module) String() string {
	if m.Own || m.Package == "" {
		return m.Path
	}
	return strings.ReplaceAll(m.Package, "-", "_") + ":" + m.Path // see manifest.Key
}

// IsStd reports whether this is the module of the standard library with the
// given path.
func (m *Module) IsStd(path string) bool {
	return m != nil && m.Package == StdPackage && m.Path == path
}

// Kind says what a symbol stands for.
type Kind uint8

const (
	Local       Kind = iota // a parameter, a part of a pattern or a local definition
	Value                   // a definition at top level
	External                // external name : Type
	Builtin                 // a function that exists without a definition
	Method                  // of a trait
	Constructor             // of a type. A record type has one too
	Type
	Trait
	Dictionary // what the IR makes of evidence, see package ir
)

// Symbol is one thing that has a name. It never changes after it was made.
type Symbol struct {
	Name   string // what it is called where it is defined
	Kind   Kind
	Module *Module // nil for what is local or built into the language
	Owner  *Symbol // the type of a constructor or the trait of a method
	Line   int     // where it is defined, in lines of its module
	// At is where its name stands there. It is only known for definitions,
	// parameters and what patterns bind.
	At diag.Span
	// CopyOf is what a local name is a copy of, in code that the IR has more than once. That
	// can be a copy itself.
	CopyOf *Symbol
}

// Copy returns another symbol for a local name.
func Copy(s *Symbol) *Symbol {
	copied := *s
	copied.CopyOf = s
	return &copied
}

// Original returns what a symbol is a copy of, or a copy of a copy, or else the symbol.
func (s *Symbol) Original() *Symbol {
	for s != nil && s.CopyOf != nil {
		s = s.CopyOf
	}
	return s
}

// NewLocal returns a symbol for something that only part of a definition sees. at
// is where its name stands, or the zero Span if it has none in the source.
func NewLocal(name string, at diag.Span) *Symbol {
	return &Symbol{Name: name, Kind: Local, Line: int(at.Line), At: at}
}

// IsStd reports whether this is what a module of the standard library defines
// under the given name.
func (s *Symbol) IsStd(path, name string) bool {
	return s.Name == name && s.Module.IsStd(path)
}

// Qualified returns the name together with the module it is from.
func (s *Symbol) Qualified() string {
	if s.Module == nil {
		return s.Name
	}
	return s.Module.String() + "." + s.Name
}

// What is built into the language. A module can define something with the same
// name, which hides these.
var (
	Int    = builtin("Int", Type)
	Float  = builtin("Float", Type)
	String = builtin("String", Type)
	Bool   = builtin("Bool", Type)
	Unit   = builtin("Unit", Type)
	List   = builtin("List", Type)

	// Fun and Tuple are the types of functions and tuples. They have no name
	// in the source.
	Fun   = builtin("Fun", Type)
	Tuple = builtin("Tuple", Type)

	// WaitingFun is the type of a function that may wait for a message. Only the IR has it,
	// see ir.Waiting.
	WaitingFun = builtin("WaitingFun", Type)

	// Never is a type without values. What nothing in a program decides gets this
	// type, as in show []. It has no name in the source either.
	Never = builtin("Never", Type)

	Num = builtin("Num", Trait)

	Not       = builtin("not", Builtin)
	Error     = builtin("error", Builtin)
	Todo      = builtin("todo", Builtin)
	ShowInt   = builtin("showInt", Builtin)
	ShowFloat = builtin("showFloat", Builtin)
)

func builtin(name string, kind Kind) *Symbol { return &Symbol{Name: name, Kind: kind} }
