// Package ir defines the A-normal form intermediate representation for RexLang.
//
// In ANF, every subexpression is named via a let binding. Function applications
// and operators take only atoms (variables or literals) as arguments. This makes
// evaluation order explicit and simplifies codegen — no stack juggling needed.
//
//	expr ::= let x : ty = cexpr in expr   -- binding
//	       | atom                          -- return/tail position
//	       | cexpr                         -- tail-position complex expr
//
//	cexpr ::= atom atom                    -- application
//	        | prim op atom atom            -- binary operator
//	        | if atom then expr else expr  -- conditional
//	        | match atom with arms         -- pattern match
//	        | record TypeName [(name,atom)] -- record creation
//	        | atom.field                   -- field access
//	        | {atom | field=atom, ...}     -- record update
//	        | [atom, ...]                  -- list literal
//	        | (atom, ...)                  -- tuple literal
//	        | \param -> expr               -- lambda (closure)
//
//	atom ::= var | int | float | string | bool | unit
//
// What has a name is a *symbol.Symbol: every variable of the program has its own,
// so a backend never has to think about scopes. It decides what to call them.
package ir

import (
	"fmt"

	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// ---------------------------------------------------------------------------
// Atoms — values that don't require further evaluation
// ---------------------------------------------------------------------------

type Atom interface{ atomNode() }

// AVar is a variable, definition, constructor, trait method or builtin.
type AVar struct {
	Sym *symbol.Symbol
	Ty  types.Type
}

type AInt struct{ Value int }
type AFloat struct{ Value float64 }
type AString struct{ Value string }
type ABool struct{ Value bool }
type AUnit struct{}

// AImplRef is a statically-resolved reference to a trait impl method
// (from the `Type:member` form). Codegen emits a direct reference to the
// impl function — no runtime dispatch.
type AImplRef struct {
	Method *symbol.Symbol // of a trait
	Target Target
}

// Target is what an impl is for: a type with any arguments.
type Target struct {
	Type *symbol.Symbol
	Size int // of a tuple
}

// String returns the name of the type, or Tuple2 for a pair.
func (t Target) String() string {
	if t.Type == symbol.Tuple {
		return fmt.Sprintf("Tuple%d", t.Size)
	}
	return t.Type.Name
}

func (AVar) atomNode()     {}
func (AInt) atomNode()     {}
func (AFloat) atomNode()   {}
func (AString) atomNode()  {}
func (ABool) atomNode()    {}
func (AUnit) atomNode()    {}
func (AImplRef) atomNode() {}

// ---------------------------------------------------------------------------
// Complex expressions — operations that produce values
// ---------------------------------------------------------------------------

type CExpr interface{ cexprNode() }

// CAtom is an atom that gets a name.
type CAtom struct{ A Atom }

// CApp is function application: func arg (both atoms).
type CApp struct {
	Func Atom
	Arg  Atom
	Ty   types.Type // result type
}

// CBinop is a binary operator: left op right.
type CBinop struct {
	Op    string
	Left  Atom
	Right Atom
	Ty    types.Type
}

// CUnaryMinus negates a numeric atom.
type CUnaryMinus struct {
	Expr Atom
	Ty   types.Type
}

// CIf is a conditional: if cond then thenBranch else elseBranch.
type CIf struct {
	Cond Atom
	Then Expr
	Else Expr
	Ty   types.Type
}

// CMatch is pattern matching on a scrutinee atom.
type CMatch struct {
	Scrutinee Atom
	Arms      []MatchArm
	Ty        types.Type
}

// MatchArm is one arm of a match expression.
type MatchArm struct {
	Pat  Pattern
	Body Expr
}

// CLambda creates a closure: \param -> body.
type CLambda struct {
	Param *symbol.Symbol
	Body  Expr
	Ty    types.Type // full function type (param -> result)
}

// CRecord creates a record value.
type CRecord struct {
	Type   *symbol.Symbol
	Fields []FieldInit
	Ty     types.Type
}

type FieldInit struct {
	Name  string
	Value Atom
}

// CFieldAccess reads a field from a record.
type CFieldAccess struct {
	Record Atom
	Field  string
	Type   *symbol.Symbol // of the record, or nil if it is not known here
	Ty     types.Type
}

// CRecordUpdate creates a new record with some fields changed.
type CRecordUpdate struct {
	Record  Atom
	Updates []FieldUpdate
	Type    *symbol.Symbol // of the record, or nil if it is not known here
	Ty      types.Type
}

type FieldUpdate struct {
	Path  []string // ["name"] or ["user", "name"] for nested
	Value Atom
}

// CList creates a list literal.
type CList struct {
	Items []Atom
	Ty    types.Type
}

// CTuple creates a tuple literal.
type CTuple struct {
	Items []Atom
	Ty    types.Type
}

// CStringInterp creates an interpolated string.
type CStringInterp struct {
	Parts []Atom // alternating string literals and expression results
}

func (CApp) cexprNode()          {}
func (CBinop) cexprNode()        {}
func (CUnaryMinus) cexprNode()   {}
func (CIf) cexprNode()           {}
func (CMatch) cexprNode()        {}
func (CLambda) cexprNode()       {}
func (CAtom) cexprNode()         {}
func (CRecord) cexprNode()       {}
func (CFieldAccess) cexprNode()  {}
func (CRecordUpdate) cexprNode() {}
func (CList) cexprNode()         {}
func (CTuple) cexprNode()        {}
func (CStringInterp) cexprNode() {}

// CAssert checks that an expression is true, panicking with a line number if not.
type CAssert struct {
	Expr Atom
	Line int
}

func (CAssert) cexprNode() {}

// ---------------------------------------------------------------------------
// Expressions — the top-level ANF form
// ---------------------------------------------------------------------------

type Expr interface{ exprNode() }

// EAtom returns an atom (variable or literal) — the base case.
type EAtom struct{ A Atom }

// EComplex evaluates a complex expression in tail position.
type EComplex struct{ C CExpr }

// ELet binds the result of a complex expression to a name, then continues.
type ELet struct {
	Sym  *symbol.Symbol // its name is _ if the value is not used
	Ty   types.Type
	Bind CExpr
	Body Expr
}

// ELetRec binds mutually recursive definitions (closures).
type ELetRec struct {
	Bindings []RecBinding
	Body     Expr
}

type RecBinding struct {
	Sym  *symbol.Symbol
	Ty   types.Type
	Bind CExpr // typically CLambda
}

func (EAtom) exprNode()    {}
func (EComplex) exprNode() {}
func (ELet) exprNode()     {}
func (ELetRec) exprNode()  {}

// ---------------------------------------------------------------------------
// Patterns (mirrored from AST but part of the IR package)
// ---------------------------------------------------------------------------

type Pattern interface{ patternNode() }

type PWild struct{}
type PVar struct{ Sym *symbol.Symbol }
type PInt struct{ Value int }
type PFloat struct{ Value float64 }
type PString struct{ Value string }
type PBool struct{ Value bool }
type PUnit struct{}
type PNil struct{}

type PCons struct {
	Head Pattern
	Tail Pattern
}

type PTuple struct{ Pats []Pattern }

type PCtor struct {
	Sym  *symbol.Symbol // the constructor
	Args []Pattern
}

type PRecord struct {
	Type   *symbol.Symbol
	Fields []PRecordField
}

type PRecordField struct {
	Name string
	Pat  Pattern
}

func (PWild) patternNode()   {}
func (PVar) patternNode()    {}
func (PInt) patternNode()    {}
func (PFloat) patternNode()  {}
func (PString) patternNode() {}
func (PBool) patternNode()   {}
func (PUnit) patternNode()   {}
func (PNil) patternNode()    {}
func (PCons) patternNode()   {}
func (PTuple) patternNode()  {}
func (PCtor) patternNode()   {}
func (PRecord) patternNode() {}

// ---------------------------------------------------------------------------
// Top-level declarations
// ---------------------------------------------------------------------------

type Decl interface{ declNode() }

// DLet is a top-level value binding.
type DLet struct {
	Sym  *symbol.Symbol // its name is _ if nothing refers to it
	Ty   types.Type
	Body Expr
}

// DLetRec is a group of mutually recursive top-level bindings.
type DLetRec struct {
	Bindings []RecBinding
}

// DType is a type with constructors or a record type.
type DType struct {
	Sym    *symbol.Symbol
	Ctors  []CtorDef
	Record *symbol.Symbol // the constructor of a record type, or nil
	Fields []string       // of a record type
	// Public says that companion files refer to the type, so that its name in
	// the generated code is documented.
	Public bool
}

type CtorDef struct {
	Sym  *symbol.Symbol
	Args int // how many arguments it has
}

// DImpl is a trait implementation.
type DImpl struct {
	Trait   *symbol.Symbol
	Target  Target
	Methods []ImplMethodDef
}

type ImplMethodDef struct {
	Sym  *symbol.Symbol // the method of the trait
	Body Expr
}

// DTest is a test declaration.
type DTest struct {
	Name string
	Body Expr
}

// DExternal is something that a companion file or a backend implements.
type DExternal struct {
	Sym *symbol.Symbol
	Ty  types.Type
}

func (DLet) declNode()      {}
func (DLetRec) declNode()   {}
func (DType) declNode()     {}
func (DImpl) declNode()     {}
func (DTest) declNode()     {}
func (DExternal) declNode() {}

// Program is the complete lowered program.
type Program struct {
	Decls []Decl
	Main  *symbol.Symbol // what a program starts with, or nil for tests
}
