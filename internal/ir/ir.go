// Package ir defines what the compiler makes of a program for the backends: one
// program in A-normal form, in which nothing is left to decide. A backend only says
// how each step is written in its language.
//
// # A-normal form
//
// Every part of an expression that has to be worked out has a name, so the order of
// evaluation is the order of the text.
//
//	expr  ::= let x : ty = cexpr in expr       ELet
//	        | let functions in expr            EFuncs
//	        | let dictionary in expr           ELetDict
//	        | atom                             EAtom
//	        | cexpr                            EComplex: the result
//	        | jump f atom ...                  EJump: f runs instead, see below
//
//	cexpr ::= f atom ... | atom atom | atom + atom | if atom then expr else expr | ...
//
//	atom  ::= variable | function | literal
//
// What has a name is a *symbol.Symbol: every variable of the program has its own,
// so a backend never has to think about scopes. It decides what to call them.
//
// # Functions
//
// A Func takes all its parameters at once. Definitions with parameters, the methods of
// impls and local functions are Funcs, and a call of one is a CCall or an EJump with all
// arguments. CPartial is a function that still needs some, AFunc one without any yet. Both
// are function values, which take one argument at a time (CApp), like every function in
// Rex. Nothing happens before a Func has all its arguments.
//
// # Traits
//
// The typed tree (package core) has evidence for every use of a constraint. Here it has
// become values, called dictionaries. A dictionary has the methods that one type has for
// one trait.
//
//   - A Func has one more parameter for each constraint of its type, in the order of
//     Scheme.Constraints. They come before the others. A method of an impl first gets
//     what the impl needs, and then what the method itself asks for.
//   - If it is known which impl a method is from, the call is one of the impl's
//     function, with the dictionaries that this needs. Otherwise Callee.Of is the
//     dictionary that has the method. A dictionary exists only for this, and to be passed on.
//   - A dictionary that depends on no parameter is made once, as a DDict. Any other is made
//     by the function whose dictionaries it depends on, at most once for each call or jump: as
//     late as possible, but not in a closure, which could run many times (ELetDict). If it is
//     the same in all rounds of a loop of one function, it is made before the first one
//     (Func.Entry). So a path makes some that it does not need: what a closure needs that
//     nothing calls, and what only another round needs.
//   - Arithmetic on a type parameter uses a dictionary of Num. Its operations are part of the
//     runtime of each backend, and so are fromInt of Std:Math and the two dictionaries.
//   - What nothing decides has the type Never. Its dictionaries (DictDef.Impl is nil) have
//     methods that can be mentioned and passed on, but stop the program if one is called.
//
// DTrait says what the dictionaries of a trait look like, and DImpl which functions
// implement a trait for a type.
//
// # Tail calls
//
// Functions that end in calls of each other are in one FuncGroup with Loop set, and these
// calls are EJumps. The backends make one loop of them, so that no jump uses stack. A
// jump gives all parameters their new values at once, and a closure keeps the values of
// its round. A local function that is only called like that is part of the function around
// it (FuncGroup.Joined), so it can jump to that one too. If it is also used in another way, it
// can exist twice, as a part and as a function (symbol.Symbol.CopyOf). So the tail calls of
// known functions never go in circles, but for functions that are in three copies already.
// loops.go says more.
//
// # Constants
//
// A DConst is evaluated once, and comes after every constant that this can need, also
// through functions and dictionaries. A constant that keeps a constraint, such as
// empty : Ord a => Set a, has no one value. It is a Func without parameters, and so is a
// method of an impl that is no function.
//
// # Waiting for messages
//
// What waits for a message has to be compiled in another way for JavaScript. Waiting finds it, for
// that backend only. It puts the result into the types: a ~> b is a function that may wait.
//
// # Types
//
// Types, type parameters and schemes are those of the typed tree. Every atom and every
// complex expression has its final type, and Callee.Types says what the type parameters of
// a function stand for. Verify checks that all of it fits together.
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

// AVar is a value with a name: a local variable, a constant, a constructor without
// arguments or an external that is no function. Types is what its type parameters stand
// for, if it has any.
type AVar struct {
	Sym   *symbol.Symbol
	Ty    types.Type
	Types []types.Type
}

// AFunc is a known function as a value. It has at least one parameter.
type AFunc struct {
	Callee
	Ty types.Type
}

type AInt struct{ Value int }
type AFloat struct{ Value float64 }
type AString struct{ Value string }
type ABool struct{ Value bool }
type AUnit struct{}

func (AVar) atomNode()    {}
func (AFunc) atomNode()   {}
func (AInt) atomNode()    {}
func (AFloat) atomNode()  {}
func (AString) atomNode() {}
func (ABool) atomNode()   {}
func (AUnit) atomNode()   {}

// Callee is a function that is known when the program is compiled, at one use.
type Callee struct {
	// Sym is a Func, an external, a constructor, a function that is built into the
	// language or, with Of, a method of a trait.
	Sym *symbol.Symbol
	// Of is the dictionary that has the method, or nil. fromInt of Std:Math counts as a
	// method of Num.
	Of *symbol.Symbol
	// Types is what the type parameters stand for, as in the typed tree. For a method of a
	// known impl they are those of Func.Scheme: first the ones of the impl.
	Types []types.Type
	// Dicts are the dictionaries that it gets, one for each of its constraints. For a method
	// with Of, the first constraint is the trait itself and not among them.
	Dicts []*symbol.Symbol
	// Params is how many arguments it takes apart from those.
	Params int
	// At is where error or todo is used, see lowerer.place. It is "" for everything else.
	At string
	// Waits says that it may wait for a message once it has all of them, see Waiting.
	Waits bool
}

// TypeOf returns the type of an atom.
func TypeOf(a Atom) types.Type {
	switch a := a.(type) {
	case AVar:
		return a.Ty
	case AFunc:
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

// CCall runs a known function with all its arguments. There can be none: then it
// works out a constant for this use, see Func.
type CCall struct {
	Callee
	Args []Atom
	Ty   types.Type // of the result
}

// CPartial is a known function with some of its arguments, but not all. It is a function
// that takes the others one by one.
type CPartial struct {
	Callee
	Args []Atom
	Ty   types.Type
}

// CApp applies a function value to one argument.
type CApp struct {
	Func Atom
	Arg  Atom
	Ty   types.Type // of the result
}

// CBinop is a binary operator: left op right. The type of the operands is that of
// the atoms, and the same for both, except for Cons. Those that compare are only for types that
// need no impl for it (core.ComparesDirectly): the lowering calls the impls of the others. If this is arithmetic and the type is a
// type parameter, Num is its dictionary, and otherwise nil.
type CBinop struct {
	Op    string
	Left  Atom
	Right Atom
	Ty    types.Type // of the result
	Num   *symbol.Symbol
	At    string // where it is, for a Div or Mod that fails, see lowerer.place
}

// CUnaryMinus negates a numeric atom. Num is as in a CBinop.
type CUnaryMinus struct {
	Expr Atom
	Ty   types.Type
	Num  *symbol.Symbol
}

// CIf is a conditional: if cond then thenBranch else elseBranch.
type CIf struct {
	Cond Atom
	Then Expr
	Else Expr
	Ty   types.Type
}

// CMatch is pattern matching on a scrutinee atom. The first arm that fits counts. Whatever the
// value is, there is one, so the last arm needs no test: it fits if no other does.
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

// CLambda creates a function without a name. \x -> \y -> body is one with two parameters:
// it takes them one by one, but nothing happens in between.
type CLambda struct {
	Params []Param // at least one
	Body   Expr
	Ty     types.Type // of the function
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

// CStringInterp creates an interpolated string. All parts are Strings: the lowering calls the
// impls of Show for the others.
type CStringInterp struct {
	Parts []Atom
}

// CBlock is an expression that takes several steps. It is the value of a general
// local definition, such as let pairs = [[], []]: the types of its steps can have the type
// parameters of the definition, which mean nothing outside of it. Everything else that
// takes several steps is a chain of lets.
type CBlock struct{ Body Expr }

// CAssert checks that an expression is true, panicking with where it is if not. If it compares two values, Values can
// have both as texts, for the message. Then this is only reached if it is false. AreTexts says that the values are Strings.
type CAssert struct {
	Expr     Atom
	At       string // "line 3", or "line 3 of src/Text.rex"
	Values   []Atom
	AreTexts bool
}

// CPosition is the number of the constructor that a value is made with: 0 for the first one of its
// type. CSameCtor says whether two values of one type have the same one.
type CPosition struct{ Value Atom }
type CSameCtor struct{ Left, Right Atom }

func (CAtom) cexprNode()         {}
func (CCall) cexprNode()         {}
func (CPartial) cexprNode()      {}
func (CApp) cexprNode()          {}
func (CBinop) cexprNode()        {}
func (CUnaryMinus) cexprNode()   {}
func (CIf) cexprNode()           {}
func (CMatch) cexprNode()        {}
func (CLambda) cexprNode()       {}
func (CRecord) cexprNode()       {}
func (CFieldAccess) cexprNode()  {}
func (CRecordUpdate) cexprNode() {}
func (CList) cexprNode()         {}
func (CTuple) cexprNode()        {}
func (CStringInterp) cexprNode() {}
func (CBlock) cexprNode()        {}
func (CAssert) cexprNode()       {}
func (CPosition) cexprNode()     {}
func (CSameCtor) cexprNode()     {}

// ---------------------------------------------------------------------------
// Expressions — the top-level ANF form
// ---------------------------------------------------------------------------

type Expr interface{ exprNode() }

// EAtom returns an atom (variable or literal) — the base case.
type EAtom struct{ A Atom }

// EComplex evaluates a complex expression in tail position.
type EComplex struct{ C CExpr }

// ELet binds the result of a complex expression to a name, then continues. The type can
// have parameters, but no constraints.
type ELet struct {
	Sym    *symbol.Symbol // its name is _ if the value is not used
	Scheme types.Scheme
	Bind   CExpr
	Body   Expr
}

// EFuncs defines local functions, which can all use each other, then continues.
type EFuncs struct {
	Groups []*FuncGroup
	Body   Expr
}

// ELetDict makes a dictionary, then continues.
type ELetDict struct {
	DictDef
	Body Expr
}

// EJump ends the round of a loop: a function of the FuncGroup that this is in starts with
// these arguments instead, and its result is the result. It can also go to a function that
// is Joined to this one. It only stands at the end of the body of a function, not in a value
// that something gets.
type EJump struct {
	Callee
	Args []Atom
	Ty   types.Type // of the result
}

func (EAtom) exprNode()    {}
func (EComplex) exprNode() {}
func (ELet) exprNode()     {}
func (EFuncs) exprNode()   {}
func (ELetDict) exprNode() {}
func (EJump) exprNode()    {}

// ---------------------------------------------------------------------------
// Functions and dictionaries
// ---------------------------------------------------------------------------

// Func is a function with a name: a definition, a method of an impl or a local function.
// Without Params it is a constant that is worked out for each use (core.Binding.PerUse).
type Func struct {
	Sym    *symbol.Symbol
	Scheme types.Scheme // without Dicts
	Dicts  []DictParam  // one for each constraint, in the same order
	Params []Param
	// Entry holds the dictionaries that are made when the function is called, before its
	// loop starts. They only depend on Dicts that are Fixed.
	Entry []DictDef
	Body  Expr
	Waits bool // see Waiting. With Params, the arrow after the last one says the same
	// Impl and Method say which method of which impl this is. Both are nil otherwise.
	Impl   *Impl
	Method *symbol.Symbol
}

// Impl says which functions implement a trait for a type: one for each method of the trait,
// in that order. They can take more arguments than the trait's MethodSlot says.
type Impl struct {
	Decl    *core.Impl
	Methods []*symbol.Symbol
}

// Param is a parameter. Fixed says that every jump passes on the value that it has, so a
// loop does not have to change it. That only counts jumps from inside of the loop: if a
// function is Joined, those that start it give the first value.
type Param struct {
	Sym   *symbol.Symbol // its name is _ if nothing mentions it
	Ty    types.Type
	Fixed bool
}

// DictParam is a dictionary that a function gets.
type DictParam struct {
	Sym *symbol.Symbol
	types.Constraint
	Fixed bool
}

// FuncGroup is one function, or several that jump to each other. Loop says that there are
// jumps at all.
//
// If it is Joined, these are no functions of their own, but parts of the one around them.
// They are only mentioned by jumps, from the end of EFuncs.Body and from each other, and can
// jump to what the function around them can jump to. From EFuncs.Body, jumps lead to each of
// them. Loop then says that they jump to each other. No more than one group of an EFuncs is
// Joined, and that is the last one. Some can be copies of functions in the other groups.
type FuncGroup struct {
	Funcs  []*Func
	Loop   bool
	Joined bool
}

// DictDef makes the dictionary of an impl. Needs has a dictionary for each constraint that
// the impl has. If Impl is nil, it is for a type without an impl: Type is Int or
// Float and Trait is Num, or Type is Never.
type DictDef struct {
	Sym   *symbol.Symbol
	Trait *symbol.Symbol
	Impl  *Impl
	Needs []*symbol.Symbol
	Type  *symbol.Symbol // if there is no Impl
}

// ---------------------------------------------------------------------------
// Patterns (mirrored from AST but part of the IR package)
// ---------------------------------------------------------------------------

// Pattern is a pattern. Ty is the type of the values that it is compared with. Those
// without one match any value, or tell the type by what they are.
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
type PNil struct{ Ty types.Type }

type PCons struct {
	Head Pattern
	Tail Pattern
	Ty   types.Type
}

type PTuple struct {
	Pats []Pattern
	Ty   types.Type
}

type PCtor struct {
	Sym  *symbol.Symbol // the constructor
	Args []Pattern
	Ty   types.Type
}

type PRecord struct {
	Type   *symbol.Symbol
	Fields []PRecordField
	Ty     types.Type
}

// POr is one of several patterns. They have no variables: see alternatives.go in package core.
type POr struct{ Alts []Pattern }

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
func (POr) patternNode()     {}

// ---------------------------------------------------------------------------
// Top-level declarations
// ---------------------------------------------------------------------------

// Decl is a declaration. They come in this order: types, externals, traits, impls,
// functions, dictionaries (each after those that it needs), constants in the order in which
// they are evaluated, and tests.
type Decl interface{ declNode() }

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

// DExternal is something that a companion file or a backend implements. It gets all its
// arguments at once, and no dictionaries.
type DExternal struct {
	Sym    *symbol.Symbol
	Scheme types.Scheme
}

// DTrait says what the dictionaries of a trait consist of.
type DTrait struct {
	Sym     *symbol.Symbol
	Methods []MethodSlot // as in the typed tree, and in the same order
}

// MethodSlot is a method in a dictionary. All dictionaries of the trait have a function
// there that takes Params arguments at once, which is also Callee.Params of its calls.
// That can be fewer than its type shows: an impl that does something before it has all
// arguments has to get those one by one.
type MethodSlot struct {
	Sym    *symbol.Symbol
	Scheme types.Scheme // see core.Method. A dictionary has to be passed for each constraint but the first
	Params int
	Waits  bool // see Waiting: the function of some impl does
}

// DImpl is an impl of which some DictDef makes a dictionary. Without one, only its
// functions count.
type DImpl struct{ *Impl }

// DFuncs defines functions. They can use everything, also what comes later.
type DFuncs struct{ FuncGroup }

// DDict is a dictionary that depends on nothing.
type DDict struct{ DictDef }

// DConst is a value that is worked out once, when the program starts.
type DConst struct {
	Sym    *symbol.Symbol // its name is _ if nothing refers to it
	Scheme types.Scheme   // without constraints
	Body   Expr
	Waits  bool // see Waiting
}

// DTest is a test declaration.
type DTest struct {
	Name  string
	Body  Expr
	Waits bool // see Waiting
	// Skip says why the target cannot run the test, or is "". Then the body is ().
	Skip string
}

func (DType) declNode()     {}
func (DExternal) declNode() {}
func (DTrait) declNode()    {}
func (DImpl) declNode()     {}
func (DFuncs) declNode()    {}
func (DDict) declNode()     {}
func (DConst) declNode()    {}
func (DTest) declNode()     {}

// Program is the complete lowered program.
type Program struct {
	Decls []Decl
	// Start is the main that the program starts with. Its only argument is the list of the
	// program's arguments, and its result the exit code. It is nil if the program consists
	// of tests, or is only there to be looked at.
	Start *Callee
	Tests bool
	// Marked says that Waiting has found out what waits. Otherwise no Waits means anything.
	Marked bool
	// Tree is what the program was made from.
	Tree *core.Program
}
