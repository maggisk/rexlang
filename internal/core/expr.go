package core

import (
	"slices"

	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// Expr is an expression: a pointer to one of the structs below.
type Expr interface {
	Type() types.Type
	// Place is what the expression covers in the source. See below.
	Place() diag.Span
	expr()
}

// # Places
//
// Every expression and pattern has a place, and it is inside of the place of what it
// is a part of (Verify). Apart from that:
//
//   - Parentheses do not belong to what is in them: the place of (x + 1) is x + 1. Those
//     of a tuple do. A larger expression that starts or ends with parentheses has them.
//   - f x y is the Lambda from x to the end and in it the Lambda from y to the end. The
//     name of a definition is at Binding.Sym.At, that of a parameter at Param.At.
//   - A let goes from the word let to the end of what comes after in. In a let-block it
//     starts at what is bound instead. A step of a test is a let from there to the end of
//     the test.
//   - The texts between ${...} have the place of the whole string, since escapes make
//     them differ from the source. What is in ${...} has its own place. In a tagged
//     template, that is so for the tag too, and for the lists that it is applied to.
//   - What the source does not have is where it comes from: the ifs of a && b are at
//     a && b, the match of let (a, b) = e in x is that let, and the first application of
//     f x y is f x. x |> f is an App at all of it, with Pipe, and there Func comes after Arg.
//   - A test with only imports has a () at the start of its line.
//
// The names of fields, in Field, Change, PathPart and PField, have no place. Arms have
// that of their pattern and body. Impls and tests only have a line.

// Node is what all expressions and patterns have.
type Node struct {
	Ty types.Type
	At diag.Span
}

func (n *Node) Type() types.Type { return n.Ty }
func (n *Node) Place() diag.Span { return n.At }

type (
	Int struct {
		Node
		Value int
	}
	Float struct {
		Node
		Value float64
	}
	String struct {
		Node
		Value string
	}
	Bool struct {
		Node
		Value bool
	}
	Unit struct{ Node }

	// Var mentions something with a name: a local variable, a definition, an
	// external, a constructor, a method of a trait or a built-in function.
	Var struct {
		Node
		Sym *symbol.Symbol
		// Types is what the type parameters of its scheme stand for here, and
		// Evidence proves its constraints, one for one. Both are empty for
		// parameters and for what a pattern binds.
		Types    []types.Type
		Evidence []Evidence
		// ByType says that the source has Type:member, so that the impl was
		// chosen there. It does not matter for what the program means.
		ByType bool
	}

	// Lambda is a function with one parameter. The type of that is in the type of
	// the function.
	Lambda struct {
		Node
		Param *symbol.Symbol // if its name is _, nothing mentions it
		Body  Expr
	}
	// App evaluates Func, then Arg, and then applies one to the other. With Pipe, the
	// source has Arg |> Func, and Arg comes first.
	App struct {
		Node
		Func, Arg Expr
		Pipe      bool
	}
	Let struct {
		Node
		Group *Group
		Body  Expr
	}
	If struct {
		Node
		Cond, Then, Else Expr
	}
	// Match has at least one arm. The checker only accepts a program if one of them
	// matches whatever the value is, which Verify does not look at.
	Match struct {
		Node
		Scrutinee Expr
		Arms      []Arm
	}

	// Binary is an operator with both operands, which always have the same type,
	// except for Cons. Op is Add, Sub, Mul, Div, Mod, Concat, Cons, Eq, Neq, Lt,
	// Gt, Leq or Geq.
	Binary struct {
		Node
		Op          string
		Left, Right Expr
		// Number proves Num for the type of the operands of Add, Sub, Mul and Div.
		// It is nil for the others.
		Number Evidence
	}
	Negate struct {
		Node
		Expr   Expr
		Number Evidence
	}

	List struct {
		Node
		Items []Expr
	}
	Tuple struct {
		Node
		Items []Expr
	}
	// Record creates a record, with all its fields in the order of the source. Its
	// type says which record it is.
	Record struct {
		Node
		Fields []Field
	}
	// Access reads a field. Which record type it is of is in the type of Record.
	Access struct {
		Node
		Record Expr
		Field  string
	}
	// Update returns a copy of a record with some changes.
	Update struct {
		Node
		Record  Expr
		Changes []Change
	}

	// Interp is a string with ${...}. Parts are the texts and the values between
	// them, which can have any type. Shows proves Show for the type of each part, if its
	// type tells how to show it (ShownByType), and is nil for the others: a String stands
	// there as it is, and for the rest the runtime looks at the value. That is so until
	// every type can have an impl of Show (plan step 4).
	Interp struct {
		Node
		Parts []Expr
		Shows []Evidence
	}
	// Assert stops the program if an expression is false. Its own type is ().
	Assert struct {
		Node
		Expr Expr
	}
)

// ShownByType reports whether a part of an Interp is shown by the impl of Show for its type.
// That is so for types that consist of what is built into the language, and that have an
// impl, which tuples of any size do not.
func ShownByType(ty types.Type, hasImpl func(types.Target) bool) bool {
	var inside func(types.Type) bool
	inside = func(ty types.Type) bool {
		con, ok := ty.(types.TCon)
		if !ok {
			return false
		}
		switch con.Sym {
		case symbol.Never:
			return true
		case symbol.Int, symbol.Float, symbol.String, symbol.Bool, symbol.Unit, symbol.List, symbol.Tuple:
			return hasImpl(con.Target()) && !slices.ContainsFunc(con.Args, func(arg types.Type) bool { return !inside(arg) })
		}
		return false
	}
	con, _ := ty.(types.TCon)
	return con.Sym != symbol.Never && con.Sym != symbol.String && inside(ty)
}

type Arm struct {
	Pat  Pattern
	Body Expr
}

type Field struct {
	Name  string
	Value Expr
}

// Change is a change of one field. The path has several parts for a field of a
// record in the record, such as user.name.
type Change struct {
	Path  []PathPart
	Value Expr
}

// PathPart is a field, and the type of the record that it is a field of.
type PathPart struct {
	Field  string
	Record types.Type
}

func (*Int) expr()    {}
func (*Float) expr()  {}
func (*String) expr() {}
func (*Bool) expr()   {}
func (*Unit) expr()   {}
func (*Var) expr()    {}
func (*Lambda) expr() {}
func (*App) expr()    {}
func (*Let) expr()    {}
func (*If) expr()     {}
func (*Match) expr()  {}
func (*Binary) expr() {}
func (*Negate) expr() {}
func (*List) expr()   {}
func (*Tuple) expr()  {}
func (*Record) expr() {}
func (*Access) expr() {}
func (*Update) expr() {}
func (*Interp) expr() {}
func (*Assert) expr() {}

// ---------------------------------------------------------------------------
// Patterns
// ---------------------------------------------------------------------------

// Pattern is a pattern: a pointer to one of the structs below. Its type is that of
// the values that it is compared with.
type Pattern interface {
	Type() types.Type
	Place() diag.Span
	pattern()
}

type (
	PWild struct{ Node }
	PVar  struct {
		Node
		Sym *symbol.Symbol
	}
	PInt struct {
		Node
		Value int
	}
	PFloat struct {
		Node
		Value float64
	}
	PString struct {
		Node
		Value string
	}
	PBool struct {
		Node
		Value bool
	}
	PUnit struct{ Node }
	PNil  struct{ Node }
	PCons struct {
		Node
		Head, Tail Pattern
	}
	PTuple struct {
		Node
		Items []Pattern
	}
	PCtor struct {
		Node
		Sym  *symbol.Symbol
		Args []Pattern
	}
	// PRecord can leave out fields. Its type says which record it is.
	PRecord struct {
		Node
		Fields []PField
	}
)

type PField struct {
	Name string
	Pat  Pattern
}

func (*PWild) pattern()   {}
func (*PVar) pattern()    {}
func (*PInt) pattern()    {}
func (*PFloat) pattern()  {}
func (*PString) pattern() {}
func (*PBool) pattern()   {}
func (*PUnit) pattern()   {}
func (*PNil) pattern()    {}
func (*PCons) pattern()   {}
func (*PTuple) pattern()  {}
func (*PCtor) pattern()   {}
func (*PRecord) pattern() {}

// ---------------------------------------------------------------------------
// Looking at all of it
// ---------------------------------------------------------------------------

// Walk calls visit for an expression and then, if that returns true, for the
// expressions in it, from left to right.
func Walk(expr Expr, visit func(Expr) bool) {
	if !visit(expr) {
		return
	}
	all := func(exprs []Expr) {
		for _, e := range exprs {
			Walk(e, visit)
		}
	}
	switch e := expr.(type) {
	case *Lambda:
		Walk(e.Body, visit)
	case *App:
		if e.Pipe {
			Walk(e.Arg, visit)
			Walk(e.Func, visit)
		} else {
			Walk(e.Func, visit)
			Walk(e.Arg, visit)
		}
	case *Let:
		for _, b := range e.Group.Bindings {
			Walk(b.Body, visit)
		}
		Walk(e.Body, visit)
	case *If:
		Walk(e.Cond, visit)
		Walk(e.Then, visit)
		Walk(e.Else, visit)
	case *Match:
		Walk(e.Scrutinee, visit)
		for _, arm := range e.Arms {
			Walk(arm.Body, visit)
		}
	case *Binary:
		Walk(e.Left, visit)
		Walk(e.Right, visit)
	case *Negate:
		Walk(e.Expr, visit)
	case *List:
		all(e.Items)
	case *Tuple:
		all(e.Items)
	case *Record:
		for _, f := range e.Fields {
			Walk(f.Value, visit)
		}
	case *Access:
		Walk(e.Record, visit)
	case *Update:
		Walk(e.Record, visit)
		for _, c := range e.Changes {
			Walk(c.Value, visit)
		}
	case *Interp:
		all(e.Parts)
	case *Assert:
		Walk(e.Expr, visit)
	}
}

// Each calls visit for the body of every definition, method of an impl and test in
// the module.
func (m *Module) Each(visit func(Expr)) {
	for _, step := range m.Steps {
		bindings := []*Binding(nil)
		if step.Group != nil {
			bindings = step.Group.Bindings
		} else {
			bindings = step.Impl.Methods
		}
		for _, b := range bindings {
			visit(b.Body)
		}
	}
	for _, t := range m.Tests {
		visit(t.Body)
	}
}
