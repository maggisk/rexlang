// Package types defines the types of Rex programs.
//
// A finished type consists of TCon and *Param only. While inference runs, a type
// can also contain *Var: a type that is not worked out yet.
package types

import (
	"fmt"
	"slices"

	"github.com/maggisk/rexlang/internal/symbol"
)

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

// Type is implemented by all type nodes.
type Type interface{ typeNode() }

// Param is a type parameter: it stands for a type that the user of something
// chooses. Like a symbol it is the thing itself, so two of them are the same only
// if they are the same pointer. It belongs to one definition, external, method,
// impl or type, and occurs nowhere outside of that.
type Param struct {
	Name string // what the source calls it, or "" if inference found it
}

// TCon is a type with its arguments. Two of them are the same type only if they
// have the same symbol, whatever it is called.
type TCon struct {
	Sym  *symbol.Symbol
	Args []Type
}

// Var is a type that inference has not worked out yet. It is mutable: once
// the type is known, Is points to it, and every type that contains the
// variable has changed with it.
type Var struct {
	ID     int32
	Level  int32            // how many enclosing definitions it was created in
	Is     Type             // what it turned out to be, or nil
	Rigid  string           // its name in a signature: it stands for any type, so it is not worked out
	Traits []*symbol.Symbol // the traits it must have, or for a rigid variable: is known to have
}

func (*Param) typeNode() {}
func (TCon) typeNode()   {}
func (*Var) typeNode()   {}

// Constraint says that what a type parameter stands for must have a trait. Since
// a parameter belongs to one thing, two constraints are the same one only if they
// are equal.
type Constraint struct {
	Trait *symbol.Symbol
	Param *Param
}

// Scheme is a type that holds for every choice of its parameters.
type Scheme struct {
	Params      []*Param
	Constraints []Constraint
	Ty          Type
}

// Prune returns what a type is at the outside: never a variable that is known.
func Prune(ty Type) Type {
	for {
		v, ok := ty.(*Var)
		if !ok || v.Is == nil {
			return ty
		}
		ty = v.Is
	}
}

// Resolve replaces every variable in a type that is known.
func Resolve(ty Type) Type {
	return Map(ty, func(leaf Type) Type { return leaf })
}

// Map replaces every type parameter and every variable that is not known yet.
// Parts that do not change are shared with the original.
func Map(ty Type, replace func(Type) Type) Type {
	ty = Prune(ty)
	con, ok := ty.(TCon)
	if !ok {
		return replace(ty)
	}
	for i, arg := range con.Args {
		changed := Map(arg, replace)
		if same(changed, arg) {
			continue
		}
		args := make([]Type, len(con.Args))
		copy(args, con.Args[:i])
		args[i] = changed
		for j := i + 1; j < len(args); j++ {
			args[j] = Map(con.Args[j], replace)
		}
		return TCon{Sym: con.Sym, Args: args}
	}
	return con
}

// Substitute replaces type parameters by types. args has one for each of params.
func Substitute(ty Type, params []*Param, args []Type) Type {
	if len(params) == 0 {
		return ty
	}
	return Map(ty, func(leaf Type) Type {
		if p, ok := leaf.(*Param); ok {
			if i := slices.Index(params, p); i >= 0 {
				return args[i]
			}
		}
		return leaf
	})
}

// same reports whether Map left a type alone.
func same(a, b Type) bool {
	switch a := a.(type) {
	case *Param:
		return Type(a) == b
	case *Var:
		return Type(a) == b
	case TCon:
		b, ok := b.(TCon)
		return ok && a.Sym == b.Sym && len(a.Args) == len(b.Args) &&
			(len(a.Args) == 0 || &a.Args[0] == &b.Args[0])
	}
	return false
}

// SameScheme reports whether two finished types say the same, apart from the names of the parameters and the
// order of the constraints. The parameters of both are in the order in which they first occur.
func SameScheme(a, b Scheme) bool {
	if len(a.Params) != len(b.Params) || len(a.Constraints) != len(b.Constraints) {
		return false
	}
	for _, c := range a.Constraints {
		c.Param = b.Params[slices.Index(a.Params, c.Param)]
		if !slices.Contains(b.Constraints, c) {
			return false
		}
	}
	args := make([]Type, len(b.Params))
	for i, p := range b.Params {
		args[i] = p
	}
	return equal(Substitute(a.Ty, a.Params, args), b.Ty)
}

func equal(a, b Type) bool {
	conA, ok := a.(TCon)
	conB, ok2 := b.(TCon)
	if !ok || !ok2 {
		return a == b
	}
	return conA.Sym == conB.Sym && slices.EqualFunc(conA.Args, conB.Args, equal)
}

// ---------------------------------------------------------------------------
// Built-in types
// ---------------------------------------------------------------------------

var (
	TInt    = TCon{Sym: symbol.Int}
	TFloat  = TCon{Sym: symbol.Float}
	TString = TCon{Sym: symbol.String}
	TBool   = TCon{Sym: symbol.Bool}
	TUnit   = TCon{Sym: symbol.Unit}
	TNever  = TCon{Sym: symbol.Never}
)

func TFun(a, b Type) Type {
	return TCon{Sym: symbol.Fun, Args: []Type{a, b}}
}

func TList(a Type) Type {
	return TCon{Sym: symbol.List, Args: []Type{a}}
}

func TTuple(ts []Type) Type {
	return TCon{Sym: symbol.Tuple, Args: ts}
}

// SplitFun returns the argument and the result of a function type, also of a symbol.WaitingFun.
func SplitFun(ty Type) (arg, result Type, ok bool) {
	con, ok := Prune(ty).(TCon)
	if !ok || con.Sym != symbol.Fun && con.Sym != symbol.WaitingFun || len(con.Args) != 2 {
		return nil, nil, false
	}
	return con.Args[0], con.Args[1], true
}

// Target is what an impl is for: a type with any arguments.
type Target struct {
	Type *symbol.Symbol
	Size int // of a tuple
}

// Target returns what an impl for the type is for.
func (t TCon) Target() Target {
	if t.Sym == symbol.Tuple {
		return Target{t.Sym, len(t.Args)}
	}
	return Target{Type: t.Sym}
}

// String returns the name of the type, or Tuple2 for a pair.
func (t Target) String() string {
	if t.Type == symbol.Tuple {
		return fmt.Sprintf("Tuple%d", t.Size)
	}
	return t.Type.Name
}
