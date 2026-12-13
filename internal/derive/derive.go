// Package derive makes the impls that types have although nobody wrote them.
//
// It makes the methods of such an impl as a typed tree (package core), as the type checker
// would make it of an impl in the source. What those need is worked out by the type checker:
// see derive.go there, which also says when a type cannot have an impl.
//
// Files:
//
//	derive.go   the traits, and what their impls are made from
//	show.go     Show
//	compare.go  Eq and Ord
//	tree.go     putting a tree together
package derive

import (
	"slices"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/resolve"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// Trait is a trait that has derived impls. It has one method.
type Trait struct {
	Sym *symbol.Symbol
	// What its method does with values: they can be compared, or shown. It says in an error what
	// cannot be done with a function.
	Verb string
	// SaysLittle is set if the method can deal with something that nobody can look into: a
	// function that is in a value, and what comes from the host language. If not, a type that
	// contains such a thing has no derived impl.
	SaysLittle bool

	method func(*maker, Shape) core.Expr
}

// Traits returns the traits that have derived impls.
func Traits(p resolve.Prelude) []*Trait {
	return []*Trait{
		{Sym: p.Show, Verb: "shown", SaysLittle: true, method: (*maker).show},
		{Sym: p.Eq, Verb: "compared", method: (*maker).eq},
		{Sym: p.Ord, Verb: "compared", method: (*maker).compare},
	}
}

// Shape is what an impl is made from: a type and what its values look like.
type Shape struct {
	// Ty is the type, with the type parameters of the impl as its arguments
	Ty types.TCon
	// Ctors is empty for a function, for an external type, and for type Nothing = {}, which has no
	// values. A tuple has one without a symbol
	Ctors []Ctor
	// At is where the type is declared. The source has no place for the methods
	At diag.Span
}

// Ctor is a constructor. The types of its arguments are in terms of the parameters of the impl.
type Ctor struct {
	Sym    *symbol.Symbol
	Args   []types.Type
	Fields []string // the names of Args, for a record
	Record bool
}

// Method returns the method of an impl for a type. evidence says where its body gets the impls
// for what is in a value.
func (t *Trait) Method(s Shape, p resolve.Prelude, evidence func(trait *symbol.Symbol, ty types.Type) core.Evidence) core.Expr {
	return t.method(&maker{prelude: p, at: s.At, evidence: evidence}, s)
}

// isSelf reports whether part of a value has the same type as the whole, with the same
// arguments. An impl for lists that end like this has to be a loop.
func (s Shape) isSelf(part types.Type) bool { return core.Equal(part, s.Ty) }

// containsItself reports whether a constructor has an argument of the type itself.
func (s Shape) containsItself() bool {
	return slices.ContainsFunc(s.Ctors, func(c Ctor) bool { return slices.ContainsFunc(c.Args, s.isSelf) })
}

// hasArguments reports whether some constructor has arguments.
func (s Shape) hasArguments() bool {
	return slices.ContainsFunc(s.Ctors, func(c Ctor) bool { return len(c.Args) > 0 })
}
