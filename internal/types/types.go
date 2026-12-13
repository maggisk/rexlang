// Package types defines the types of Rex programs.
//
// A finished type consists of TCon and TVar only. While inference runs, a type
// can also contain *Var: a type that is not worked out yet.
package types

import (
	"fmt"

	"github.com/maggisk/rexlang/internal/symbol"
)

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

// Type is implemented by all type nodes.
type Type interface{ typeNode() }

// TVar is a named type variable. In a Scheme it is one of Vars.
type TVar struct{ Name string }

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
	ID     int
	Level  int              // how many enclosing definitions it was created in
	Is     Type             // what it turned out to be, or nil
	Rigid  string           // its name in a signature: it stands for any type, so it is never worked out
	Traits []*symbol.Symbol // the traits it must have, or for a rigid variable: is known to have
}

func (TVar) typeNode() {}
func (TCon) typeNode() {}
func (*Var) typeNode() {}

// Constraint says that a type variable must have a trait.
type Constraint struct {
	Trait *symbol.Symbol
	Var   string // type variable name
}

// Scheme is a type that holds for every choice of its variables.
type Scheme struct {
	Vars        []string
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

// Map replaces every variable in a type that is not known yet, whether named
// or not. Parts that do not change are shared with the original.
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

// same reports whether Map left a type alone.
func same(a, b Type) bool {
	switch a := a.(type) {
	case TVar:
		return a == b
	case *Var:
		return Type(a) == b
	case TCon:
		b, ok := b.(TCon)
		return ok && a.Sym == b.Sym && len(a.Args) == len(b.Args) &&
			(len(a.Args) == 0 || &a.Args[0] == &b.Args[0])
	}
	return false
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

// SplitFun returns the argument and the result of a function type.
func SplitFun(ty Type) (arg, result Type, ok bool) {
	con, ok := Prune(ty).(TCon)
	if !ok || con.Sym != symbol.Fun || len(con.Args) != 2 {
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
