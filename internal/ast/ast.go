// Package ast defines the AST node types for RexLang.
//
// The parser only fills in names. Package resolve finds out what they mean: it
// returns the same tree with a symbol next to every name. Names keep what the
// source says, such as A.Click for something of another module, because error
// messages use them.
package ast

import (
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/symbol"
)

// ---------------------------------------------------------------------------
// Interfaces
// ---------------------------------------------------------------------------

// Expr is the interface all expression nodes implement.
type Expr interface{ exprNode() }

// Pattern is the interface all pattern nodes implement.
type Pattern interface{ patternNode() }

// TySyntax is the interface all type syntax nodes implement.
type TySyntax interface{ tySyntaxNode() }

// ---------------------------------------------------------------------------
// Patterns
// ---------------------------------------------------------------------------

// At is where a pattern is. A list such as [a, b] is made of several patterns,
// which all have the place of the whole.

type PWild struct{ At diag.Span } // _
type PUnit struct{ At diag.Span } // ()
type PVar struct {                // x
	Name string
	Sym  *symbol.Symbol
	At   diag.Span
}
type PInt struct { // 42
	Value int
	At    diag.Span
}
type PFloat struct { // 3.14
	Value float64
	At    diag.Span
}
type PString struct { // "hello"
	Value string
	At    diag.Span
}
type PBool struct { // true / false
	Value bool
	At    diag.Span
}
type PNil struct{ At diag.Span } // []
type PCons struct {              // [h|t]
	Head, Tail Pattern
	At         diag.Span
}
type PTuple struct { // (a, b)
	Pats []Pattern
	At   diag.Span
}
type PCtor struct {
	Name string
	Sym  *symbol.Symbol // the constructor
	Args []Pattern
	At   diag.Span
}
type PRecord struct {
	TypeName string
	Sym      *symbol.Symbol // the constructor, which has the name of the type
	Fields   []PRecordField
	At       diag.Span
}

// POr is one of several patterns: a | b. Each has the same variables, and a variable is one symbol in all of them.
type POr struct {
	Alts []Pattern // at least two, and none of them is a POr
	At   diag.Span
}
type PRecordField struct {
	Name string
	Pat  Pattern
	At   diag.Span // of the name
}

func (PWild) patternNode()   {}
func (PUnit) patternNode()   {}
func (PVar) patternNode()    {}
func (PInt) patternNode()    {}
func (PFloat) patternNode()  {}
func (PString) patternNode() {}
func (PBool) patternNode()   {}
func (PNil) patternNode()    {}
func (PCons) patternNode()   {}
func (PTuple) patternNode()  {}
func (PCtor) patternNode()   {}
func (PRecord) patternNode() {}
func (POr) patternNode()     {}

// ---------------------------------------------------------------------------
// Binary operator symbols
// ---------------------------------------------------------------------------

var BinopSym = map[string]string{
	"Add":    "+",
	"Sub":    "-",
	"Mul":    "*",
	"Div":    "/",
	"Mod":    "%",
	"Eq":     "==",
	"Lt":     "<",
	"Gt":     ">",
	"Leq":    "<=",
	"Geq":    ">=",
	"Neq":    "!=",
	"Concat": "++",
	"And":    "&&",
	"Or":     "||",
	"Cons":   "::",
}

// ---------------------------------------------------------------------------
// Expressions
// ---------------------------------------------------------------------------

// Line is the source line that an error about the node belongs to, starting at 1.
// Zero means unknown. At is all that the node covers, without parentheses around
// it. Nodes that the parser adds have the place of what they are made from, and
// the text in a string with "${...}" that of the string. The typed tree keeps these
// places, and the comment in core/expr.go has all the details.

type IntLit struct {
	Value int
	Line  int
	At    diag.Span
}
type FloatLit struct {
	Value float64
	Line  int
	At    diag.Span
}
type StringLit struct {
	Value string
	Line  int
	At    diag.Span
}
type BoolLit struct {
	Value bool
	Line  int
	At    diag.Span
}
type UnitLit struct {
	Line int
	At   diag.Span
}
type Var struct {
	Name string
	Line int
	Sym  *symbol.Symbol
	At   diag.Span
}

type UnaryMinus struct {
	Expr Expr
	Line int
	At   diag.Span
}

type Binop struct {
	Op    string
	Left  Expr
	Right Expr
	Line  int
	At    diag.Span
}

type If struct {
	Cond     Expr
	ThenExpr Expr
	ElseExpr Expr
	Line     int
	Col      int
	At       diag.Span
}

type Let struct {
	Name      string
	NameAt    diag.Span
	Sym       *symbol.Symbol
	Pattern   string // when it is the value of a top-level pattern: what that looks like
	Recursive bool
	Exported  bool
	Signature *TypeAnnotation // of a local definition, in the line above it, or nil
	Body      Expr
	InExpr    Expr // nil = top-level
	Line      int
	Col       int
	At        diag.Span
}

// Fun is a function of one parameter: a name, or a pattern that takes the argument apart. f x y = e is
// f = \x -> \y -> e.
type Fun struct {
	Param   string // or "" if it is a pattern
	Pat     Pattern
	ParamAt diag.Span      // all of the parameter, with the parentheses around a pattern
	Sym     *symbol.Symbol // the parameter
	Body    Expr
	Line    int
	At      diag.Span
}

// ParamText returns the parameter the way that it is written.
func (f Fun) ParamText() string {
	if f.Pat == nil {
		return f.Param
	}
	return ParamText(f.Pat)
}

type App struct {
	Func Expr
	Arg  Expr
	Pipe bool // written as Arg |> Func
	Line int
	At   diag.Span
}

type Match struct {
	Scrutinee Expr
	Arms      []MatchArm
	Line      int
	Col       int
	At        diag.Span
}

type MatchArm struct {
	Pat      Pattern
	Body     Expr
	Line     int // line of 'when' keyword
	Col      int // col of 'when' keyword
	BodyLine int // line of first token in body
	BodyCol  int // col of first token in body
}

type TypeDecl struct {
	Name         string
	NameAt       diag.Span
	Sym          *symbol.Symbol
	Exported     bool
	Opaque       bool
	Params       []string
	Ctors        []CtorDef
	RecordFields []RecordFieldDef // non-nil for record types (mutually exclusive with Ctors)
	RecordCtor   *symbol.Symbol   // the constructor of a record type, which has the same name
	AliasType    TySyntax         // non-nil for type aliases (mutually exclusive with Ctors/RecordFields)
	External     bool             // external type Name: values come from the host language
	Line         int
}

type RecordFieldDef struct {
	Name string
	Type TySyntax
	At   diag.Span // of the name
}

type RecordCreate struct {
	TypeName string
	Sym      *symbol.Symbol // the constructor, which has the name of the type
	Fields   []RecordFieldExpr
	Line     int
	At       diag.Span
}

type RecordFieldExpr struct {
	Name  string
	Value Expr
	At    diag.Span // of the name
}

type FieldAccess struct {
	Record Expr
	Field  string
	Line   int
	At     diag.Span
}

type RecordUpdate struct {
	Record  Expr
	Updates []RecordFieldUpdate
	Line    int
	At      diag.Span
}

type RecordFieldUpdate struct {
	Path  []string // ["name"] for flat, ["user", "name"] for nested
	Value Expr
	At    diag.Span // of the path
}

type CtorDef struct {
	Name     string
	NameAt   diag.Span
	Sym      *symbol.Symbol
	ArgTypes []TySyntax
}

type StringInterp struct {
	Parts []Expr
	Line  int
	At    diag.Span
}

type TaggedTemplate struct {
	Tag     string
	Sym     *symbol.Symbol
	Strings []string // literal string fragments (len = len(Values) + 1)
	Values  []Expr   // interpolated expressions
	Line    int
	At      diag.Span
}

type ListLit struct {
	Items []Expr
	Line  int
	At    diag.Span
}
type TupleLit struct {
	Items []Expr
	Line  int
	At    diag.Span
}

type LetPat struct {
	Exported bool
	Pat      Pattern
	Body     Expr
	InExpr   Expr // nil = top-level
	Line     int
	Col      int
	At       diag.Span
}

type LetRec struct {
	Bindings []LetRecBinding
	InExpr   Expr // nil = top-level
	Line     int
	Col      int
	At       diag.Span
}

type LetRecBinding struct {
	Name      string
	NameAt    diag.Span
	Sym       *symbol.Symbol
	Exported  bool
	Signature *TypeAnnotation // or nil
	Body      Expr
	Line      int
}

// Do is a line of a let that only does something: let println x in rest. The type of Body has
// to be (). In a test, such a line is just an expression in TestDecl.Body.
type Do struct {
	Body   Expr
	InExpr Expr // nil if there is no 'in', which is an error
	Line   int  // where Body starts
	Col    int
	At     diag.Span
}

// Bind is a line x <- e of a let. If e is an Ok or a Just, x is the value in it. If not, the let
// ends there and gives that Err or Nothing.
type Bind struct {
	Pat     Pattern
	ArrowAt diag.Span // the <-
	Body    Expr
	InExpr  Expr // nil if there is no 'in', which is an error
	Line    int
	Col     int
	At      diag.Span
}

type Import struct {
	Module   string // e.g. "std:List"
	ModuleAt diag.Span
	Names    []string // selective import names (empty when alias form)
	NamesAt  []diag.Span
	Alias    string // e.g. "L" (empty when selective form)
	AliasAt  diag.Span
	Line     int
}

// DotAccess is a value of another module. Package resolve turns it into a Var
// with a name such as A.update.
type DotAccess struct {
	ModuleName string
	FieldName  string
	Line       int
	At         diag.Span
}

// TypeMember is the statically-resolved `Type:member` form (e.g. Card:decode).
// Written without whitespace: PascalCaseIdent ':' lowercaseIdent.
type TypeMember struct {
	TypeName string
	Sym      *symbol.Symbol // the type
	Member   string
	Line     int
	At       diag.Span
}

// Decodes reports whether this is Card:decode or Card:decoder, for which nobody has to import anything.
func (t TypeMember) Decodes() bool { return t.Member == "decode" || t.Member == "decoder" }

type Export struct {
	Names   []string
	NamesAt []diag.Span
	Line    int
}

// Trait/impl declarations

type TraitDecl struct {
	Name     string
	NameAt   diag.Span
	Sym      *symbol.Symbol
	Exported bool
	Param    string
	Methods  []TraitMethod
	Line     int
}

type TraitMethod struct {
	Name   string
	NameAt diag.Span
	Sym    *symbol.Symbol
	Type   TySyntax
	Line   int
}

type ImplDecl struct {
	TraitName  string
	TraitAt    diag.Span
	Trait      *symbol.Symbol
	TargetType TySyntax
	Methods    []ImplMethod
	Line       int
}

type ImplMethod struct {
	Name   string
	Sym    *symbol.Symbol // the method of the trait, or nil if it has none of that name
	Body   Expr
	Line   int
	NameAt diag.Span
}

// Test declarations

type TestDecl struct {
	Name  string
	Line  int
	Body  []Expr
	Lines []int // where each of Body starts. The place of a let-block is only its first line
}

type Assert struct {
	Expr Expr
	Line int
	At   diag.Span
}

// Type annotations (optional, for documentation / checking)

type TypeAnnotation struct {
	Name   string
	NameAt diag.Span
	Type   TySyntax
	Line   int
}

// External declarations — functions implemented in a host language (Go, JS).
// The type is checked, but no Rex body exists.
type ExternalDecl struct {
	Name     string
	NameAt   diag.Span
	Sym      *symbol.Symbol
	Type     TySyntax
	Exported bool
	Line     int
}

// PlatformDecl declares what the file for each target defines: platform name : Type
// in Foo.rex is about Foo.native.rex and Foo.browser.rex.
type PlatformDecl struct {
	Name     string
	NameAt   diag.Span
	Type     TySyntax
	Exported bool
	Line     int
}

// Implement exprNode for all expression types
func (IntLit) exprNode()         {}
func (FloatLit) exprNode()       {}
func (StringLit) exprNode()      {}
func (BoolLit) exprNode()        {}
func (UnitLit) exprNode()        {}
func (Var) exprNode()            {}
func (UnaryMinus) exprNode()     {}
func (Binop) exprNode()          {}
func (If) exprNode()             {}
func (Let) exprNode()            {}
func (Fun) exprNode()            {}
func (App) exprNode()            {}
func (Match) exprNode()          {}
func (StringInterp) exprNode()   {}
func (TaggedTemplate) exprNode() {}
func (TypeDecl) exprNode()       {}
func (ListLit) exprNode()        {}
func (TupleLit) exprNode()       {}
func (LetPat) exprNode()         {}
func (LetRec) exprNode()         {}
func (Do) exprNode()             {}
func (Bind) exprNode()           {}
func (Import) exprNode()         {}
func (DotAccess) exprNode()      {}
func (TypeMember) exprNode()     {}
func (Export) exprNode()         {}
func (TraitDecl) exprNode()      {}
func (ImplDecl) exprNode()       {}
func (TestDecl) exprNode()       {}
func (Assert) exprNode()         {}
func (TypeAnnotation) exprNode() {}
func (ExternalDecl) exprNode()   {}
func (PlatformDecl) exprNode()   {}
func (RecordCreate) exprNode()   {}
func (FieldAccess) exprNode()    {}
func (RecordUpdate) exprNode()   {}

// ---------------------------------------------------------------------------
// Type syntax nodes
// ---------------------------------------------------------------------------

// TyName is a type without arguments, or a type variable.
// At is where the name is. The rest of a type has no place.

type TyName struct {
	Name string
	Sym  *symbol.Symbol // nil for a variable
	At   diag.Span
}
type TyApp struct {
	Name string
	Sym  *symbol.Symbol
	Args []TySyntax
	At   diag.Span
}
type TyFun struct {
	Arg TySyntax
	Ret TySyntax
}
type TyList struct{ Elem TySyntax }
type TyTuple struct{ Elems []TySyntax }
type TyUnit struct{}
type TyRecord struct {
	Fields []TyRecordField
}
type TyRecordField struct {
	Name string
	Type TySyntax
}

type TyConstraint struct {
	Trait string
	Sym   *symbol.Symbol // the trait
	Var   string
	At    diag.Span // of the name of the trait
}

type TyConstrained struct {
	Constraints []TyConstraint
	Inner       TySyntax
}

func (TyName) tySyntaxNode()        {}
func (TyApp) tySyntaxNode()         {}
func (TyFun) tySyntaxNode()         {}
func (TyList) tySyntaxNode()        {}
func (TyTuple) tySyntaxNode()       {}
func (TyUnit) tySyntaxNode()        {}
func (TyRecord) tySyntaxNode()      {}
func (TyConstrained) tySyntaxNode() {}
