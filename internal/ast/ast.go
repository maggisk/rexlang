// Package ast defines the AST node types for RexLang.
//
// The parser only fills in names. Package resolve finds out what they mean: it
// returns the same tree with a symbol next to every name. Names keep what the
// source says, such as A.Click for something of another module, because error
// messages use them.
package ast

import "github.com/maggisk/rexlang/internal/symbol"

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

type PWild struct{} // _
type PUnit struct{} // ()
type PVar struct {  // x
	Name string
	Sym  *symbol.Symbol
}
type PInt struct{ Value int }           // 42
type PFloat struct{ Value float64 }     // 3.14
type PString struct{ Value string }     // "hello"
type PBool struct{ Value bool }         // true / false
type PNil struct{}                      // []
type PCons struct{ Head, Tail Pattern } // [h|t]
type PTuple struct{ Pats []Pattern }    // (a, b)
type PCtor struct {
	Name string
	Sym  *symbol.Symbol // the constructor
	Args []Pattern
}
type PRecord struct {
	TypeName string
	Sym      *symbol.Symbol // the constructor, which has the name of the type
	Fields   []PRecordField
}
type PRecordField struct {
	Name string
	Pat  Pattern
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

// Line is the source line of a node, starting at 1. Zero means unknown.

type IntLit struct {
	Value int
	Line  int
}
type FloatLit struct {
	Value float64
	Line  int
}
type StringLit struct {
	Value string
	Line  int
}
type BoolLit struct {
	Value bool
	Line  int
}
type UnitLit struct{ Line int }
type Var struct {
	Name string
	Line int
	Sym  *symbol.Symbol
}

type UnaryMinus struct {
	Expr Expr
	Line int
}

type Binop struct {
	Op    string
	Left  Expr
	Right Expr
	Line  int
}

type If struct {
	Cond     Expr
	ThenExpr Expr
	ElseExpr Expr
	Line     int
	Col      int
}

type Let struct {
	Name      string
	Sym       *symbol.Symbol
	Pattern   string // when it is the value of a top-level pattern: what that looks like
	Recursive bool
	Exported  bool
	Body      Expr
	InExpr    Expr // nil = top-level
	Line      int
	Col       int
}

type Fun struct {
	Param string
	Sym   *symbol.Symbol // the parameter
	Body  Expr
	Line  int
}

type App struct {
	Func Expr
	Arg  Expr
	Line int
}

type Match struct {
	Scrutinee Expr
	Arms      []MatchArm
	Line      int
	Col       int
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
}

type RecordCreate struct {
	TypeName string
	Sym      *symbol.Symbol // the constructor, which has the name of the type
	Fields   []RecordFieldExpr
	Line     int
}

type RecordFieldExpr struct {
	Name  string
	Value Expr
}

type FieldAccess struct {
	Record Expr
	Field  string
	Line   int
	Type   *Found // of the record
}

type RecordUpdate struct {
	Record  Expr
	Updates []RecordFieldUpdate
	Line    int
}

type RecordFieldUpdate struct {
	Path  []string // ["name"] for flat, ["user", "name"] for nested
	Types []*Found // of the record that each part of the path is a field of
	Value Expr
}

// Found is a symbol that does not follow from a name. Package resolve makes
// room for it and the type checker fills it in.
type Found struct{ Sym *symbol.Symbol }

type CtorDef struct {
	Name     string
	Sym      *symbol.Symbol
	ArgTypes []TySyntax
}

type StringInterp struct {
	Parts []Expr
	Line  int
}

type TaggedTemplate struct {
	Tag     string
	Sym     *symbol.Symbol
	Strings []string // literal string fragments (len = len(Values) + 1)
	Values  []Expr   // interpolated expressions
	Line    int
}

type ListLit struct {
	Items []Expr
	Line  int
}
type TupleLit struct {
	Items []Expr
	Line  int
}

type LetPat struct {
	Exported bool
	Pat      Pattern
	Body     Expr
	InExpr   Expr // nil = top-level
	Line     int
	Col      int
}

type LetRec struct {
	Bindings []LetRecBinding
	InExpr   Expr // nil = top-level
	Line     int
	Col      int
}

type LetRecBinding struct {
	Name     string
	Sym      *symbol.Symbol
	Exported bool
	Body     Expr
	Line     int
}

type Import struct {
	Module string   // e.g. "std:List"
	Names  []string // selective import names (empty when alias form)
	Alias  string   // e.g. "L" (empty when selective form)
	Line   int
}

// DotAccess is a value of another module. Package resolve turns it into a Var
// with a name such as A.update.
type DotAccess struct {
	ModuleName string
	FieldName  string
	Line       int
}

// TypeMember is the statically-resolved `Type:member` form (e.g. Card:decode).
// Written without whitespace: PascalCaseIdent ':' lowercaseIdent.
type TypeMember struct {
	TypeName string
	Sym      *symbol.Symbol // the type
	Member   string
	Method   *Found // of the trait that has the member
	Line     int
}

type Export struct {
	Names []string
	Line  int
}

// Trait/impl declarations

type TraitDecl struct {
	Name     string
	Sym      *symbol.Symbol
	Exported bool
	Param    string
	Methods  []TraitMethod
	Line     int
}

type TraitMethod struct {
	Name string
	Sym  *symbol.Symbol
	Type TySyntax
	Line int
}

type ImplDecl struct {
	TraitName  string
	Trait      *symbol.Symbol
	TargetType TySyntax
	Methods    []ImplMethod
	Line       int
}

type ImplMethod struct {
	Name string
	Sym  *symbol.Symbol // the method of the trait, or nil if it has none of that name
	Body Expr
	Line int
}

// Test declarations

type TestDecl struct {
	Name string
	Line int
	Body []Expr
}

type Assert struct {
	Expr Expr
	Line int
}

// Type annotations (optional, for documentation / checking)

type TypeAnnotation struct {
	Name string
	Type TySyntax
	Line int
}

// External declarations — functions implemented in a host language (Go, JS).
// The type is checked, but no Rex body exists.
type ExternalDecl struct {
	Name     string
	Sym      *symbol.Symbol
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
func (RecordCreate) exprNode()   {}
func (FieldAccess) exprNode()    {}
func (RecordUpdate) exprNode()   {}

// ---------------------------------------------------------------------------
// Type syntax nodes
// ---------------------------------------------------------------------------

// TyName is a type without arguments, or a type variable.
type TyName struct {
	Name string
	Sym  *symbol.Symbol // nil for a variable
}
type TyApp struct {
	Name string
	Sym  *symbol.Symbol
	Args []TySyntax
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
