package core

import (
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// Expr is an expression: a pointer to one of the structs below.
type Expr interface {
	Type() types.Type
	// Place is what the expression covers in the source. An expression that the
	// source does not have is where it comes from.
	Place() diag.Span
	expr()
}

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
	App struct {
		Node
		Func, Arg Expr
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
	// them, which can have any type.
	Interp struct {
		Node
		Parts []Expr
	}
	// Assert stops the program if an expression is false. Its own type is ().
	Assert struct {
		Node
		Expr Expr
	}
)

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
		Walk(e.Func, visit)
		Walk(e.Arg, visit)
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
