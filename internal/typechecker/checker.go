// Package typechecker infers and checks the types of Rex programs.
//
// It is Hindley-Milner inference with mutable type variables. Each variable
// knows the level of the definition it was created in, which is all that
// generalizing needs: there is no environment to search or copy, so checking
// takes time proportional to the size of the program.
//
// What is expected of an expression travels inwards: check compares an
// expression with a type, infer asks for its type. What a signature says is
// therefore known inside the body.
//
// Files:
//
//	checker.go     the state, and how a module is checked from start to end
//	modules.go     loading imported modules
//	declare.go     types, traits, externals and signatures
//	typesyntax.go  from the syntax of a type to the type
//	order.go       which definitions depend on which
//	define.go      definitions: inferring, generalizing and checking signatures
//	expr.go        expressions
//	operators.go   operators
//	records.go     field access and update
//	patterns.go    patterns
//	coverage.go    missing and unreachable match arms
//	unify.go       making types equal, and the traits types must have
//	impls.go       impls and what they need of their type arguments
//	usage.go       what the values of a type are made of
//	errors.go      error messages
package typechecker

import (
	"slices"

	"github.com/maggisk/rexlang/internal/ast"
	"github.com/maggisk/rexlang/internal/types"
)

// Warning is something suspicious in a program that does not stop it.
type Warning struct {
	Line int
	Msg  string
	Todo bool // a todo is left. Commands that make a finished program reject it
}

// checker holds the state of checking one module.
type checker struct {
	base *Module // what every module can use: the Prelude
	declarations
	globals     map[string]*binding
	groups      map[string]*group // top-level definitions not yet checked, by name
	impls       []*instance       // those of this module
	unfinished  []unfinishedType
	localTypes  map[string]bool
	localTraits map[string]bool
	srcRoot     string // src/ directory of the module, or ""
	warnings    []Warning

	lastID int
	frame
}

// frame is the state of checking one top-level definition, impl method or test.
// Checking one can make it necessary to check another first, in its own frame.
type frame struct {
	scope    scope
	level    int
	trail    *[]change // where attempt records changes to variables
	missing  []missingTrait
	fields   []*fieldUse  // fields of records of a type that is not known yet
	numbers  []*types.Var // what has to be a number
	compared []comparison // what is compared with == or <
	cells    bool         // something mentioned that makes cells. See binding
	building []*unit      // what is being checked, after what made that necessary
}

// inFrame runs f in a new frame.
func (tc *checker) inFrame(f func() error) error {
	outer := tc.frame
	tc.frame = frame{building: outer.building}
	err := f()
	tc.frame = outer
	return err
}

// fresh returns a type that is not known yet.
func (tc *checker) fresh() *types.Var {
	tc.lastID++
	return &types.Var{ID: tc.lastID, Level: tc.level}
}

// lookup finds a name. Definitions further down are checked first when needed.
func (tc *checker) lookup(name string) (*binding, error) {
	if b := tc.scope.names[name]; b != nil {
		return b, nil
	}
	if b := tc.globals[name]; b != nil {
		return b, nil
	}
	if g := tc.groups[name]; g != nil {
		if err := tc.checkGroup(g); err != nil {
			return nil, err
		}
		return tc.globals[name], nil
	}
	return nil, nil
}

// checkModule checks the declarations of a module, and its tests if asked to.
func (tc *checker) checkModule(exprs []ast.Expr, withTests bool) error {
	top, err := collect(exprs)
	if err != nil {
		return err
	}
	for _, imp := range top.imports {
		if err := tc.importModule(imp, func(name string, b *binding) { tc.globals[name] = b }); err != nil {
			return atLine(err, imp.Line)
		}
	}
	if err := tc.declareTypes(top.types); err != nil {
		return err
	}
	if err := tc.declareTraits(top.traits); err != nil {
		return err
	}
	if err := tc.declareExternals(top.externals); err != nil {
		return err
	}
	if err := tc.declareSignatures(top); err != nil {
		return err
	}
	if err := tc.declareImpls(top.impls); err != nil {
		return err
	}
	groups := tc.groupDefinitions(top)
	for _, g := range groups {
		if err := tc.checkGroup(g); err != nil {
			return err
		}
	}
	for _, inst := range tc.impls {
		if err := tc.checkImpl(inst); err != nil {
			return err
		}
	}
	// Checking an impl can undo a definition that relied on it
	for _, g := range groups {
		if err := tc.checkGroup(g); err != nil {
			return err
		}
	}
	if withTests {
		for _, test := range top.tests {
			if err := tc.checkTest(test); err != nil {
				return atLine(err, test.Line)
			}
		}
	}
	return tc.finishTypes(top)
}

// warn adds a warning. A definition can be checked twice, see checkImpl.
func (tc *checker) warn(w Warning) {
	if !slices.Contains(tc.warnings, w) {
		tc.warnings = append(tc.warnings, w)
	}
}

// typeEnv returns the types of all top-level names.
func (tc *checker) typeEnv() TypeEnv {
	env := make(TypeEnv, len(tc.globals))
	for name, b := range tc.globals {
		env[name] = b.scheme
	}
	return env
}

// CheckProgram checks the types of a program. srcRoot is the src/ directory
// that its modules are in, or "".
func CheckProgram(exprs []ast.Expr, srcRoot string) (TypeEnv, []Warning, error) {
	tc, err := newChecker(srcRoot)
	if err != nil {
		return nil, nil, err
	}
	if isPrelude(exprs, tc.base) {
		tc = checkerOn(builtins(), srcRoot)
	}
	err = tc.checkModule(exprs, true)
	slices.SortStableFunc(tc.warnings, func(a, b Warning) int { return a.Line - b.Line })
	if err != nil {
		return nil, tc.warnings, err
	}
	return tc.typeEnv(), tc.warnings, nil
}

// CheckMain makes sure that a program has a main function the runtime can call.
func CheckMain(env TypeEnv) error {
	main, ok := env["main"]
	if !ok {
		return errorAt(0, "no main function — add 'export main args = ...'")
	}
	tc := checkerOn(builtins(), "")
	want := types.TFun(types.TList(types.TString), types.TInt)
	if tc.unify(want, tc.instantiate(main)) != nil {
		return errorAt(0, "main must have type List String -> Int, got %s", types.SchemeToString(main))
	}
	return nil
}
