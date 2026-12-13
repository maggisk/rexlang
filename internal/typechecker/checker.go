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
//	impls.go       impls
//	requirements.go which traits type variables need
//	cells.go       why an actor has one type of message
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
	top  *topLevel
	declarations
	globals     map[string]*binding
	impls       []*instance        // those of this module
	required    []requirement      // see requirements.go, also for the next three
	inferred    []*binding         // top-level definitions without a signature
	signed      []signedDefinition // those with one
	methods     []checkedMethod    // of impls
	unfinished  []unfinishedType
	cellTraits  map[string]*cellSource // traits of which an impl can create cells, see cells.go
	localTypes  map[string]bool
	localTraits map[string]bool
	srcRoot     string // src/ directory of the module, or ""
	warnings    []Warning

	lastID int
	line   int       // of the expression that is being checked
	trail  *[]change // where attempt records changes to variables
	frame
}

// frame is the state of checking one group of top-level definitions, impl method
// or test.
type frame struct {
	scope    scope
	level    int
	fields   []*fieldUse  // fields of records of a type that is not known yet
	numbers  []*types.Var // what has to be a number
	compared []comparison // what is compared with == or <
	cells    *cellSource  // a name was mentioned that can create cells, see cells.go
}

// fresh returns a type that is not known yet.
func (tc *checker) fresh() *types.Var {
	tc.lastID++
	return &types.Var{ID: tc.lastID, Level: tc.level}
}

// lookup finds a name, or returns nil.
func (tc *checker) lookup(name string) *binding {
	if b := tc.scope.names[name]; b != nil {
		return b
	}
	return tc.globals[name]
}

// purpose says what a module is checked for.
type purpose int

const (
	forImport  purpose = iota // by another module, which does not see its tests
	forFile                   // on its own
	forProgram                // to run it: it starts with main
)

// checkModule checks the declarations of a module.
func (tc *checker) checkModule(exprs []ast.Expr, why purpose) error {
	top, err := collect(exprs)
	if err != nil {
		return err
	}
	tc.top = top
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
	groups, err := tc.groupDefinitions()
	if err != nil {
		return err
	}
	for _, group := range groups {
		if err := tc.checkGroup(group); err != nil {
			return err
		}
	}
	for _, inst := range tc.impls {
		for _, m := range inst.decl.Methods {
			if err := tc.checkImplMethod(inst, m); err != nil {
				return atLine(err, m.Line)
			}
		}
	}
	if why == forProgram {
		if err := tc.checkMain(); err != nil {
			return err
		}
	}
	if why != forImport {
		for _, test := range top.tests {
			if err := tc.checkTest(test); err != nil {
				return atLine(err, test.Line)
			}
		}
	}
	if err := tc.finishTypes(top); err != nil {
		return err
	}
	return tc.finishRequirements()
}

// checkMain checks the function that a program starts with, if it has one. The
// command that runs the program makes sure that it does.
func (tc *checker) checkMain() error {
	i := slices.IndexFunc(tc.top.definitions, func(d *definition) bool { return d.name == "main" })
	if i < 0 {
		return nil
	}
	main := tc.top.definitions[i]
	if _, ok := main.body.(ast.Fun); !ok {
		return errorAt(main.line, "main has to be a function, because the program starts by calling it: main args = ...")
	}
	tc.frame = frame{}
	tc.line = main.line
	b := tc.globals["main"]
	want := types.TFun(types.TList(types.TString), types.TInt)
	if c := tc.unify(want, tc.instantiate(b)); c != nil {
		return errorAt(main.line, "main must have type List String -> Int, got %s", types.SchemeToString(b.scheme))
	}
	return nil
}

func (tc *checker) warn(w Warning) {
	tc.warnings = append(tc.warnings, w)
}

// typeEnv returns the types of all top-level names.
func (tc *checker) typeEnv() TypeEnv {
	env := make(TypeEnv, len(tc.globals))
	for name, b := range tc.globals {
		env[name] = b.scheme
	}
	return env
}

// CheckProgram checks the types of a file that is going to run, so if it has a
// main function, that has to be one to start with. srcRoot is the src/ directory
// that its modules are in, or "".
func CheckProgram(exprs []ast.Expr, srcRoot string) (TypeEnv, []Warning, error) {
	return checkFile(exprs, srcRoot, forProgram)
}

// CheckFile checks the types of a file that can be a library. A function called
// main is nothing special there.
func CheckFile(exprs []ast.Expr, srcRoot string) (TypeEnv, []Warning, error) {
	return checkFile(exprs, srcRoot, forFile)
}

func checkFile(exprs []ast.Expr, srcRoot string, why purpose) (TypeEnv, []Warning, error) {
	tc, err := newChecker(srcRoot)
	if err != nil {
		return nil, nil, err
	}
	if isPrelude(exprs, tc.base) {
		tc = checkerOn(builtins(), srcRoot)
	}
	err = tc.checkModule(exprs, why)
	slices.SortStableFunc(tc.warnings, func(a, b Warning) int { return a.Line - b.Line })
	if err != nil {
		return nil, tc.warnings, err
	}
	return tc.typeEnv(), tc.warnings, nil
}

// CheckHasMain makes sure that a program has a main function. CheckProgram has
// already checked the one it has.
func CheckHasMain(env TypeEnv) error {
	if _, ok := env["main"]; !ok {
		return errorAt(0, "no main function — add 'export main args = ...'")
	}
	return nil
}
