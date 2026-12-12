// Package types defines the types of Rex programs.
//
// A finished type consists of TCon and TVar only. While inference runs, a type
// can also contain *Var: a type that is not worked out yet.
package types

import "fmt"

// ---------------------------------------------------------------------------
// Type error
// ---------------------------------------------------------------------------

// TypeError is an error in a program, found by the type checker.
type TypeError struct {
	Msg    string
	Line   int    // source line (0 = unknown)
	File   string // the file the error is in, when that is not the one being compiled
	Source string // the text of that file, to show the line
}

func (e *TypeError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("line %d: %s", e.Line, e.Msg)
	}
	return e.Msg
}

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

// Type is implemented by all type nodes.
type Type interface{ typeNode() }

// TVar is a named type variable. In a Scheme it is one of Vars.
type TVar struct{ Name string }

// TCon is a type constructor with its arguments.
type TCon struct {
	Name string
	Args []Type
}

// Var is a type that inference has not worked out yet. It is mutable: once
// the type is known, Is points to it, and every type that contains the
// variable has changed with it.
type Var struct {
	ID     int
	Level  int      // how many enclosing definitions it was created in
	Is     Type     // what it turned out to be, or nil
	Rigid  string   // its name in a signature: it stands for any type, so it is never worked out
	Traits []string // the traits it must have, or for a rigid variable: is known to have
}

func (TVar) typeNode() {}
func (TCon) typeNode() {}
func (*Var) typeNode() {}

// Constraint says that a type variable must have a trait.
type Constraint struct {
	Trait string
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
	v, ok := ty.(*Var)
	if !ok || v.Is == nil {
		return ty
	}
	v.Is = Prune(v.Is)
	return v.Is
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
		return TCon{Name: con.Name, Args: args}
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
		return ok && a.Name == b.Name && len(a.Args) == len(b.Args) &&
			(len(a.Args) == 0 || &a.Args[0] == &b.Args[0])
	}
	return false
}

// ---------------------------------------------------------------------------
// Built-in types
// ---------------------------------------------------------------------------

var (
	TInt    = TCon{Name: "Int"}
	TFloat  = TCon{Name: "Float"}
	TString = TCon{Name: "String"}
	TBool   = TCon{Name: "Bool"}
	TUnit   = TCon{Name: "Unit"}
)

func TFun(a, b Type) Type {
	return TCon{Name: "Fun", Args: []Type{a, b}}
}

func TList(a Type) Type {
	return TCon{Name: "List", Args: []Type{a}}
}

func TTuple(ts []Type) Type {
	return TCon{Name: "Tuple", Args: ts}
}

// SplitFun returns the argument and the result of a function type.
func SplitFun(ty Type) (arg, result Type, ok bool) {
	con, ok := Prune(ty).(TCon)
	if !ok || con.Name != "Fun" || len(con.Args) != 2 {
		return nil, nil, false
	}
	return con.Args[0], con.Args[1], true
}
