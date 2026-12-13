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
//	        | { expr }                     -- block (see CBlock)
//
//	atom ::= var | int | float | string | bool | unit
//
// What has a name is a *symbol.Symbol: every variable of the program has its own,
// so a backend never has to think about scopes. It decides what to call them.
//
// The program is made from the typed tree (package core). Types, type parameters and
// evidence are the same as there: every atom and every complex expression has its
// final type, and an AVar has the types and the evidence of that mention. Verify
// checks that they still fit together.
package ir

import (
	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// ---------------------------------------------------------------------------
// Atoms — values that don't require further evaluation
// ---------------------------------------------------------------------------

type Atom interface{ atomNode() }

// AVar is a variable, definition, constructor, trait method or builtin. Types and
// Evidence are for the type parameters and constraints of its scheme, see core.Var.
type AVar struct {
	Sym      *symbol.Symbol
	Ty       types.Type
	Types    []types.Type
	Evidence []core.Evidence
}

type AInt struct{ Value int }
type AFloat struct{ Value float64 }
type AString struct{ Value string }
type ABool struct{ Value bool }
type AUnit struct{}

// AImplRef is a method of a certain impl. Codegen emits a direct reference to the
// impl function — no runtime dispatch. The rest is as for an AVar that mentions the
// method: the first piece of evidence is the impl, which is for Target.
//
// It stands for Type:member, and for methods that run-time dispatch cannot find an
// impl for, because their first argument is not a value of the type. Once impls are
// passed along (plan step 3), every mention of a method with a known impl can be
// like this.
type AImplRef struct {
	Method   *symbol.Symbol // of a trait
	Target   types.Target
	Ty       types.Type
	Types    []types.Type
	Evidence []core.Evidence
}

func (AVar) atomNode()     {}
func (AInt) atomNode()     {}
func (AFloat) atomNode()   {}
func (AString) atomNode()  {}
func (ABool) atomNode()    {}
func (AUnit) atomNode()    {}
func (AImplRef) atomNode() {}

// TypeOf returns the type of an atom.
func TypeOf(a Atom) types.Type {
	switch a := a.(type) {
	case AVar:
		return a.Ty
	case AImplRef:
		return a.Ty
	case AInt:
		return types.TInt
	case AFloat:
		return types.TFloat
	case AString:
		return types.TString
	case ABool:
		return types.TBool
	}
	return types.TUnit
}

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

// CBinop is a binary operator: left op right. The type of the operands is that of
// the atoms, and the same for both, except for Cons. Number proves Num for it if
// this is arithmetic, see core.Binary.
type CBinop struct {
	Op     string
	Left   Atom
	Right  Atom
	Ty     types.Type // result type
	Number core.Evidence
}

// CUnaryMinus negates a numeric atom.
type CUnaryMinus struct {
	Expr   Atom
	Ty     types.Type
	Number core.Evidence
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
	Type   *symbol.Symbol // of the record
	Ty     types.Type
}

// CRecordUpdate creates a new record with some fields changed.
type CRecordUpdate struct {
	Record  Atom
	Updates []FieldUpdate
	Ty      types.Type
}

type FieldUpdate struct {
	Path  []string         // ["name"] or ["user", "name"] for nested
	Types []*symbol.Symbol // of the record that each part of the path is a field of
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
	Parts []Atom // string literals and expression results, which can have any type
}

// CBlock is an expression that takes several steps. It is the value of a general
// local definition: its steps can have the type parameters and the evidence of the
// definition, which mean nothing outside of it. Everything else that takes several
// steps is a chain of lets.
type CBlock struct{ Body Expr }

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
func (CBlock) cexprNode()        {}

// CAssert checks that an expression is true, panicking with where it is if not.
type CAssert struct {
	Expr Atom
	At   string // "line 3", or "line 3 of src/Text.rex"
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

// ELet binds the result of a complex expression to a name, then continues. PerUse
// says that a value depends on the evidence of each use, see core.Binding.
type ELet struct {
	Sym    *symbol.Symbol // its name is _ if the value is not used
	Scheme types.Scheme
	PerUse bool
	Bind   CExpr
	Body   Expr
}

// ELetRec binds mutually recursive definitions (closures).
type ELetRec struct {
	Bindings []RecBinding
	Body     Expr
}

type RecBinding struct {
	Sym    *symbol.Symbol
	Scheme types.Scheme
	Bind   CExpr // a CLambda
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
type PVar struct {
	Sym *symbol.Symbol
	Ty  types.Type
}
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

// DLet is a top-level value binding. PerUse is as in an ELet.
type DLet struct {
	Sym    *symbol.Symbol // its name is _ if nothing refers to it
	Scheme types.Scheme
	PerUse bool
	Body   Expr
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
	// Decl has the types of everything in it
	Decl *core.Type
}

type CtorDef struct {
	Sym  *symbol.Symbol
	Args int // how many arguments it has
}

// DImpl is a trait implementation. Impl is the same in the typed tree: evidence
// refers to it, and it has the type parameters and constraints that the bodies of
// the methods use.
type DImpl struct {
	Trait   *symbol.Symbol
	Target  types.Target
	Impl    *core.Impl
	Methods []ImplMethodDef // one for each method of the trait, in that order
}

type ImplMethodDef struct {
	Sym    *symbol.Symbol // the method of the trait
	Scheme types.Scheme   // see core.Impl
	PerUse bool
	Body   Expr
}

// DTest is a test declaration.
type DTest struct {
	Name string
	Body Expr
}

// DExternal is something that a companion file or a backend implements.
type DExternal struct {
	Sym    *symbol.Symbol
	Scheme types.Scheme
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
	// Start mentions it with the type that it starts with, and the evidence for
	// that.
	Start AVar
	// Tree is what the program was made from.
	Tree *core.Program
	// Missing has what the backends cannot do yet, by the definition it is in. What
	// always runs, or is always kept, stands under nil: impls, tests and _ = ...
	Missing map[*symbol.Symbol]error
}
