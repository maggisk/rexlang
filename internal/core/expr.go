package core

import (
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
//   - A parameter that is a pattern has no name, so Param.At is the zero Span. What takes it apart is a
//     Match in the innermost Lambda, from the pattern to the end. So the Lambdas on the way there start at the
//     pattern too: f (a, b) y is twice the Lambda from (a, b) to the end.
//   - A let goes from the word let to the end of what comes after in. In a let-block it
//     starts at its line instead. A step of a test is a let from there to the end of
//     the test.
//   - The texts between ${...} have the place of the whole string, since escapes make
//     them differ from the source. What is in ${...} has its own place. In a tagged
//     template, that is so for the tag too, and for the lists that it is applied to.
//   - What the source does not have is where it comes from: the ifs of a && b are at
//     a && b, the match of let (a, b) = e in x is that let, and the first application of
//     f x y is f x. x |> f is an App at all of it, with Pipe, and there Func comes after Arg.
//   - x <- e in y is a Match at that let. What passes the Err on is at the <-.
//   - A test with only imports has a () at the start of its line.
//   - Everything in a derived impl (Impl.Derived) is at the start of the line of its type.
//     Who looks for what is at a place in the source has to leave those out.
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
	// Match has at least one arm, and one of them matches whatever the value is. So if no
	// other does, it is the last one, and the backends do not look. That it is so is checked in
	// the IR.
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
		// Evidence proves what the operator needs of the type of its operands: Num for Add,
		// Sub, Mul and Div, Eq for Eq and Neq, and Ord for Lt, Gt, Leq and Geq. It is nil for
		// the others. Numbers, strings and Bools are compared directly nevertheless, see
		// ComparesDirectly.
		Evidence Evidence
		// NaNLast says that Lt, Gt, Leq or Geq is true for two Floats if that is what compare says. A
		// NaN is equal to itself then and comes after all other numbers. It is set where the type was
		// a type parameter in the source, see Specialize.
		NaNLast bool
	}
	Negate struct {
		Node
		Expr     Expr
		Evidence Evidence // of Num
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
	// them, which can have any type. Shows proves Show for the type of each part, which
	// becomes text right after it was worked out. It is nil for a String, which stands there as
	// it is.
	Interp struct {
		Node
		Parts []Expr
		Shows []Evidence
	}
	// Assert stops the program if an expression is false. Its own type is (). If Show is set, Expr is a
	// Binary that compares, and Show proves Show for the type of its operands: the message has their values.
	Assert struct {
		Node
		Expr Expr
		Show Evidence
	}

	// Position is the number of the constructor that a value is made with: 0 for the first
	// one of its type. SameCtor says whether two values of one type have the same constructor.
	// Only derived impls have these. They take the same time for all constructors, and a match
	// can have to look at one after the other. The type is one with constructors, and no record.
	Position struct {
		Node
		Value Expr
	}
	SameCtor struct {
		Node
		Left, Right Expr
	}
)

// ComparesDirectly reports whether an operator such as == compares values of a type itself, and
// not with the impl of Eq or Ord for the type. The result is what the impl says, but not for a NaN (see
// Binary.NaNLast). The impls for these types are written with the operators.
func ComparesDirectly(op string, ty types.Type) bool {
	con, _ := ty.(types.TCon)
	switch con.Sym {
	case symbol.Int, symbol.Float, symbol.String:
		return true
	case symbol.Bool:
		return op == "Eq" || op == "Neq"
	}
	return false
}

// Orders reports whether an operator says which of two values comes first: Lt, Gt, Leq or Geq.
func Orders(op string) bool { return op == "Lt" || op == "Gt" || op == "Leq" || op == "Geq" }

// Compares reports whether an operator compares two values: Eq, Neq, or one that orders.
func Compares(op string) bool { return op == "Eq" || op == "Neq" || Orders(op) }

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

func (*Int) expr()      {}
func (*Float) expr()    {}
func (*String) expr()   {}
func (*Bool) expr()     {}
func (*Unit) expr()     {}
func (*Var) expr()      {}
func (*Lambda) expr()   {}
func (*App) expr()      {}
func (*Let) expr()      {}
func (*If) expr()       {}
func (*Match) expr()    {}
func (*Binary) expr()   {}
func (*Negate) expr()   {}
func (*List) expr()     {}
func (*Tuple) expr()    {}
func (*Record) expr()   {}
func (*Access) expr()   {}
func (*Update) expr()   {}
func (*Interp) expr()   {}
func (*Assert) expr()   {}
func (*Position) expr() {}
func (*SameCtor) expr() {}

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
	// POr is one of several patterns. The first one that matches gives the variables. Each has all
	// variables, so one symbol stands in several places of a pattern, but only in different alternatives.
	POr struct {
		Node
		Alts []Pattern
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
func (*POr) pattern()     {}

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
	case *Position:
		Walk(e.Value, visit)
	case *SameCtor:
		Walk(e.Left, visit)
		Walk(e.Right, visit)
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
