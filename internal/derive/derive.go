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
//	json.go     Encode and Decode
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
	// What its method does with values: it can compare them, or they can be compared. That says in an
	// error what cannot be done with a function.
	Does, Done string
	// SaysLittle is set if the method can deal with something that nobody can look into: a
	// function that is in a value, and what comes from the host language. If not, a type that
	// contains such a thing has no derived impl.
	SaysLittle bool

	method func(*maker, Shape) core.Expr
	// leavesOutMaybe is set if the method deals with a field that is a Maybe itself, and only needs
	// an impl for what can be in there.
	leavesOutMaybe bool
	program        *resolve.Program
}

// Traits returns the traits that have derived impls. Those for JSON are only there if the program has
// the modules with them.
func Traits(p *resolve.Program) []*Trait {
	traits := []*Trait{
		{Sym: p.Prelude.Show, Does: "show", Done: "shown", SaysLittle: true, method: (*maker).show},
		{Sym: p.Prelude.Eq, Does: "compare", Done: "compared", method: (*maker).eq},
		{Sym: p.Prelude.Ord, Does: "compare", Done: "compared", method: (*maker).compare},
	}
	if p.Json.Encode != nil {
		traits = append(traits, &Trait{Sym: p.Json.Encode, Does: "encode", Done: "encoded", leavesOutMaybe: true, method: (*maker).encode})
	}
	if p.Json.Decode != nil {
		traits = append(traits, &Trait{Sym: p.Json.Decode, Does: "decode", Done: "decoded", leavesOutMaybe: true, method: (*maker).decoder})
	}
	for _, t := range traits {
		t.program = p
	}
	return traits
}

// Needs returns the type of what is in an argument of a constructor, for which an impl needs an impl. That
// is the type of the argument, but Encode and Decode need nothing for a Maybe that is a field: due : Maybe Int
// can be left out, and otherwise it is an Int.
func (t *Trait) Needs(c Ctor, i int) types.Type {
	if t.leavesOutMaybe {
		ty, _ := t.maker(Shape{}, nil).withoutMaybe(c, i)
		return ty
	}
	return c.Args[i]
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
func (t *Trait) Method(s Shape, evidence func(trait *symbol.Symbol, ty types.Type) core.Evidence) core.Expr {
	return t.method(t.maker(s, evidence), s)
}

func (t *Trait) maker(s Shape, evidence func(trait *symbol.Symbol, ty types.Type) core.Evidence) *maker {
	return &maker{prelude: t.program.Prelude, json: t.program.Json, at: s.At, evidence: evidence}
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
