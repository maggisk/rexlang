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
// The names in the program have been resolved, so everything that has one is a
// symbol here. Names only occur in messages.
//
// Files:
//
//	checker.go     how a program is checked from start to end
//	env.go         what is known about types, traits and names
//	declare.go     types, traits, externals and signatures
//	typesyntax.go  from the syntax of a type to the type
//	define.go      definitions: inferring, generalizing and checking signatures
//	expr.go        expressions
//	effects.go     lines that only do something
//	arrows.go      x <- e in a let
//	operators.go   operators
//	records.go     field access and update
//	patterns.go    patterns
//	coverage.go    missing and unreachable match arms
//	unify.go       making types equal, and the traits types must have
//	impls.go       impls
//	derive.go      impls of Show, Eq, Ord, Encode and Decode that nobody wrote
//	requirements.go which traits type variables need
//	values.go      constants, and what working them out does
//	finish.go      the typed tree: final types, and which impls each use needs
//	cells.go       why an actor has one type of message
//	usage.go       what the values of a type are made of
//	errors.go      error messages
//	advice.go      finding what to change when an error has its cause elsewhere
package typechecker

import (
	"maps"
	"slices"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/derive"
	"github.com/maggisk/rexlang/internal/diag"
	"github.com/maggisk/rexlang/internal/resolve"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// Result is what the checker found out about a program.
type Result struct {
	// Warnings are about the entry modules and the other ones of the project. For
	// modules of other packages they only say when a todo is left: a program with
	// one is not finished, but nobody here can do something about the rest.
	Warnings []*diag.Diagnostic
	// Program is the typed program. After an error it only has the modules that
	// come before it. The entry modules are complete if the error is in a test.
	Program *core.Program

	bindings map[*symbol.Symbol]*binding
	types    map[*symbol.Symbol]*TypeInfo
	locals   map[*symbol.Symbol]local // those of entry modules
	fields   []fieldNamed             // the same
	methods  []methodNamed            // the same
	checks   int                      // how often a module was checked, for tests
}

// Check checks the types of a program. If one of the entry modules is going to
// run, starts says so: its main has to be a function to start with. An error is
// a *diag.Diagnostic or diag.Errors: what does not depend on a mistake is checked too.
// There is a result in any case, for the warnings.
func Check(p *resolve.Program, starts func(*resolve.Module) bool) (*Result, error) {
	prog := &program{
		source:   p,
		tree:     &core.Program{},
		bindings: map[*symbol.Symbol]*binding{},
		types:    maps.Clone(builtinTypes),
		known:    map[*resolve.Module]knowledge{},
		trees:    map[*symbol.Symbol]*core.Binding{},
		mentions: map[*core.Binding]*mentioned{},
		derives:  derive.Traits(p),
		derived:  map[instanceKey]*instance{},
		modules:  map[*symbol.Module]*core.Module{},
	}
	result := &Result{Program: prog.tree, bindings: prog.bindings, types: prog.types, locals: map[*symbol.Symbol]local{}}
	defer func() { result.checks = prog.checks }()
	keep := func(tc *checker) {
		if tc.module.Source.Entry {
			tc.keepLocals()
			maps.Copy(result.locals, tc.kept)
			result.fields = append(result.fields, tc.fieldsNamed...)
			result.methods = append(result.methods, tc.methodsNamed...)
			tc.kept, tc.fieldsNamed, tc.methodsNamed = nil, nil, nil
		}
	}
	warn := func(tc *checker) {
		slices.SortStableFunc(tc.warnings, func(a, b *diag.Diagnostic) int { return a.Line - b.Line })
		for _, w := range tc.warnings {
			if w.Todo || tc.module.ID.Own || tc.module.Source.Entry {
				result.Warnings = append(result.Warnings, tc.module.Source.Report(w))
			}
		}
	}
	var errs []*diag.Diagnostic
	report := func(tc *checker, startsHere bool) {
		var found []*diag.Diagnostic
		for i, f := range tc.failures {
			d := f.err
			if i < mostAdvised {
				d = diag.Of(prog.advise(tc, f, startsHere))
			}
			found = append(found, d)
		}
		errs = append(errs, tc.module.Source.ReportAll(diag.Together(found))...)
	}
	broken := map[*resolve.Module]bool{} // those that have an error, or import something that has one
	isBroken := func(m *resolve.Module) bool { return broken[m] }
	var entries []*checker
	for _, m := range p.Modules {
		if slices.ContainsFunc(m.Imports, isBroken) {
			broken[m] = true
			continue
		}
		startsHere := starts != nil && m.Source.Entry && starts(m)
		tc, err := prog.check(m, startsHere, nil)
		keep(tc)
		if err == nil && m.Source.Entry {
			entries = append(entries, tc)
			continue
		}
		warn(tc)
		if err != nil {
			broken[m] = true
			report(tc, startsHere)
		}
	}
	// Tests can use modules that use the tested one
	for _, tc := range entries {
		imported := func(t *resolve.Test) bool { return slices.ContainsFunc(t.Imports, isBroken) }
		if slices.ContainsFunc(tc.module.Tests, imported) {
			warn(tc)
			continue
		}
		err := tc.checkTests()
		keep(tc)
		warn(tc)
		if err != nil {
			report(tc, starts != nil && starts(tc.module))
		}
	}
	return result, diag.Together(errs)
}

// program holds what is known about all modules.
type program struct {
	source   *resolve.Program
	tree     *core.Program
	bindings map[*symbol.Symbol]*binding  // of everything at top level
	types    map[*symbol.Symbol]*TypeInfo // also the built-in ones
	known    map[*resolve.Module]knowledge
	checks   int                              // how often a module was checked
	trees    map[*symbol.Symbol]*core.Binding // of definitions at top level that are complete
	mentions map[*core.Binding]*mentioned     // see order.go
	derives  []*derive.Trait                  // the traits of which types have impls that nobody wrote
	derived  map[instanceKey]*instance        // those impls, as far as something needed them. See derive.go
	modules  map[*symbol.Module]*core.Module  // those that are complete

	forFunctions *instance // see shownFunction
}

// checker holds the state of checking one module.
type checker struct {
	*program
	module *resolve.Module
	knowledge
	alternatives map[*symbol.Symbol]alternative // the variables of those before the one that is checked

	definitions  []*definition
	definitionOf map[*symbol.Symbol]*definition // the same, by name
	uses         [][]int                        // what the definitions and impls use, see resolve.Module.Uses
	impls        []*instance                    // those of this module
	required     []requirement                  // see requirements.go, also for the next three
	inferred     []inferredDefinition           // without a signature and with type parameters
	signed       []signedDefinition             // those with one
	methods      []checkedMethod                // of impls
	unfinished   []unfinishedType               // see finishTypes
	needs        map[instanceKey][]need         // what impls need, if the module was checked before, see requirements.go
	heads        map[instanceKey]*instance      // derived impls of which this is not known, see derive.go
	notClosed    map[*instance]bool             // derived impls that this module can use, see closed
	derivedHere  []*instance                    // derived impls that belong to this module
	held         []heldBack                     // see keepOneType
	endless      []endless                      // see usesItself
	open         map[*symbol.Symbol]bool        // constants that keep their constraints nevertheless, see advice.go
	ownTree      *core.Module                   // see finish.go, also for the next two
	general      map[*symbol.Symbol]*binding    // local definitions with type parameters
	loose        []looseTree                    // what is in no definition
	cellTraits   map[*symbol.Symbol]*cellSource // traits of which an impl can create cells, see cells.go
	warnings     []*diag.Diagnostic
	lines        []effectLine // those of which the type is not known yet, see decideLines

	// The types that have a name here, and the records among them by field name.
	// See recordsWith
	typesInScope []*symbol.Symbol
	print        types.Printer // prints types for the reader of the module
	withField    map[string][]*TypeInfo

	// What is being checked: the number of a definition, or after those of an impl, as in
	// uses, or after those of a test
	current int
	// The last error that can be due to something else in the module, and the hint that
	// it ends with. See advice.go
	explained *diag.Diagnostic
	hinted    string
	failures  []failure    // the errors
	skipped   map[int]bool // definitions and impls that use one with an error, by number, so nobody knows whether they have one too

	kept         map[*symbol.Symbol]local // the local names of an entry module, see editor.go
	fieldsNamed  []fieldNamed
	methodsNamed []methodNamed

	usedMain   bool // main counts as something that can start a program, see checkMain
	ignoreMain bool // it must not

	lastID int32
	line   int       // of the expression that is being checked
	place  diag.Span // all of it
	trying bool      // attempt records changes to variables in trail
	trail  []change
	frame
}

// frame is the state of checking one group of top-level definitions, impl method
// or test.
type frame struct {
	locals  map[*symbol.Symbol]local
	level   int32
	fields  []*fieldUse  // fields of records of a type that is not known yet
	numbers []*types.Var // what has to be a number
	asked   []asked      // what operators and strings need, see ask
	// The definitions at top level that are being inferred, and their types
	group      []*definition
	groupTypes []types.Type
	cells      *cellSource // a name was mentioned that can create cells, see cells.go
	// It is a definition whose type only a declaration with platform says
	onlyDeclared bool
	// The type variables of the signatures around this place, from the outside, and those of the impl. The
	// signature of a local definition can use them, and shares notes that it does
	around []aroundVariable
	shares []shared
}

// failure is an error, with what is needed to find better advice for it.
type failure struct {
	err       *diag.Diagnostic
	explained *diag.Diagnostic
	hinted    string
	current   int
}

// fail notes an error. The checker goes on with what does not depend on the wrong part.
func (tc *checker) fail(err error) {
	for _, d := range diag.All(err) {
		tc.failures = append(tc.failures, failure{d, tc.explained, tc.hinted, tc.current})
	}
}

// problems returns the errors that were found, or nil.
func (tc *checker) problems() error {
	errs := make([]*diag.Diagnostic, len(tc.failures))
	for i, f := range tc.failures {
		errs[i] = f.err
	}
	return diag.Together(errs)
}

// startFrame starts with a new group, method or test.
func (tc *checker) startFrame() {
	tc.keepLocals()
	clear(tc.locals)
	tc.frame = frame{locals: tc.locals}
}

// local is what a local name stands for: a value of one type, such as a parameter,
// or a definition.
type local struct {
	ty      types.Type
	binding *binding
}

// checker returns the checker for a module. The modules it imports have been
// checked.
func (p *program) checker(m *resolve.Module) *checker {
	p.checks++
	// If it was checked before, nothing of that is in the result
	delete(p.modules, m.ID)
	maps.DeleteFunc(p.derived, func(_ instanceKey, inst *instance) bool { return inst.home == m.ID })
	tc := &checker{
		program:      p,
		module:       m,
		knowledge:    builtinKnowledge.clone(),
		definitionOf: map[*symbol.Symbol]*definition{},
		general:      map[*symbol.Symbol]*binding{},
		needs:        map[instanceKey][]need{},
		heads:        map[instanceKey]*instance{},
		notClosed:    map[*instance]bool{},
		skipped:      map[int]bool{},
		typesInScope: m.TypesInScope(),
		print:        types.Printer{In: m.Names()},
		uses:         m.Uses(),
		frame:        frame{locals: map[*symbol.Symbol]local{}},
	}
	for _, imported := range m.Imports {
		tc.knowledge.add(p.known[imported])
	}
	return tc
}

// fresh returns a type that is not known yet.
func (tc *checker) fresh() *types.Var {
	tc.lastID++
	return &types.Var{ID: tc.lastID, Level: tc.level}
}

// lookup returns the type of a definition, or nil for a parameter and what a
// pattern binds.
func (tc *checker) lookup(s *symbol.Symbol) *binding {
	if b := tc.locals[s].binding; b != nil {
		return b
	}
	if b := tc.bindings[s]; b != nil {
		return b
	}
	return builtinValues[s]
}

// checkModule checks the declarations of a module. starts says that the program
// starts with its main.
func (tc *checker) checkModule(starts bool) error {
	if err := tc.checkDefinitions(starts); err != nil {
		return err
	}
	if err := tc.finish(); err == errCheckAgain {
		return err
	} else if err != nil {
		tc.fail(err)
	}
	return tc.problems()
}

// checkDefinitions is the first part of that. After it, types that nothing has decided
// are still open.
func (tc *checker) checkDefinitions(starts bool) error {
	m := tc.module
	tc.declareTypes(m.Types)
	if len(tc.failures) == 0 {
		tc.declareTraits(m.Traits)
		tc.declareExternals(m.Externals)
		tc.declareSignatures(m.Definitions)
	}
	if len(tc.failures) == 0 {
		tc.declareImpls(m.Impls)
	}
	if len(tc.failures) > 0 {
		return tc.problems()
	}
	groups, err := tc.groupDefinitions()
	if err != nil {
		tc.fail(err)
		return tc.problems()
	}
	unknown := map[int]bool{} // definitions of which nobody knows the type because of an error
	usesUnknown := func(number int) bool {
		return len(unknown) > 0 && slices.ContainsFunc(tc.uses[number], func(used int) bool { return unknown[used] })
	}
	for _, group := range groups {
		skip := slices.ContainsFunc(group, func(d *definition) bool { return usesUnknown(d.number) })
		if !skip {
			lines := slices.Clone(tc.lines)
			err := tc.checkGroup(group)
			if err == nil {
				continue
			}
			tc.fail(err)
			tc.lines = lines
			// What it has said about constants without a complete type can be wrong
			for _, u := range tc.unfinished {
				for _, d := range group {
					unknown[u.def.number] = unknown[u.def.number] || slices.Contains(tc.uses[d.number], u.def.number)
				}
			}
		}
		for _, d := range group {
			tc.skipped[d.number] = skip
			unknown[d.number] = d.sig == nil
		}
	}
	for i, inst := range tc.impls {
		tc.current = len(tc.definitions) + i
		if usesUnknown(tc.current) {
			tc.skipped[tc.current] = true
			continue
		}
		for _, m := range inst.decl.Methods {
			if err := tc.checkImplMethod(inst, m); err != nil {
				tc.fail(diag.AtLine(err, m.Line))
			}
		}
	}
	if tc.ignoreMain || len(tc.failures) > 0 {
		return tc.problems()
	}
	if err := tc.checkMain(starts); err != nil {
		tc.fail(err)
	}
	return tc.problems()
}

// finish completes what was checked, now that everything is known.
func (tc *checker) finish() error {
	if err := tc.finishTypes(); err != nil {
		return err
	}
	if err := tc.finishRequirements(); err != nil {
		return err
	}
	if err := tc.addTree(); err != nil {
		return err
	}
	tc.known[tc.module] = tc.knowledge.clone()
	return nil
}

// checkTests checks the tests of a module, whose types are final by now: it means
// the same whether it is tested or not.
func (tc *checker) checkTests() error {
	if len(tc.module.Tests) == 0 {
		return nil
	}
	for i, test := range tc.module.Tests {
		tc.current = len(tc.uses) + i
		tree, err := tc.checkTest(test)
		if err != nil {
			tc.fail(diag.AtLine(err, test.Line))
			tc.lines = nil
			continue
		}
		tc.ownTree.Tests = append(tc.ownTree.Tests, &core.Test{Name: test.Name, Line: test.Line, Body: tree})
	}
	if len(tc.failures) == 0 {
		if err := tc.finishRequirements(); err != nil {
			tc.fail(err)
		}
	}
	return tc.problems()
}

// checkMain makes the main of a module a function from List String to Int, if it can
// be one. That can decide the type of something that main uses. If the program starts
// with it, it has to be one. Otherwise it is a function like any other, but the module
// means the same. If the module turns out to be wrong in that case, main must not be the
// reason, see program.check.
func (tc *checker) checkMain(starts bool) error {
	i := slices.IndexFunc(tc.definitions, func(d *definition) bool { return d.sym == tc.module.Main() })
	if i < 0 {
		return nil
	}
	main := tc.definitions[i]
	if main.parameters() == 0 {
		if !starts {
			return nil
		}
		return diag.At(errorAt(main.line, "main has to be a function, because the program starts by calling it: main args = ..."), main.line, main.sym.At)
	}
	tc.startFrame()
	tc.line, tc.place = main.line, main.sym.At
	b := tc.bindings[main.sym]
	want := types.TFun(types.TList(types.TString), types.TInt)
	if !starts {
		args := make([]types.Type, len(b.scheme.Params)) // without constraints, since nothing calls it
		for i := range args {
			args[i] = tc.fresh()
		}
		tc.usedMain = tc.attempt(want, types.Substitute(b.scheme.Ty, b.scheme.Params, args)) == nil
		return nil
	}
	ty, args := tc.instantiate(b)
	if c := tc.unify(want, ty); c != nil {
		s := tc.print.Symbols(symbol.String, symbol.Int)
		return diag.At(errorAt(main.line, "main must have type List %s -> %s, got %s", s[0], s[1], tc.print.Scheme(b.scheme)), main.line, main.sym.At)
	}
	tc.tree.Start = &core.Var{Node: node(want, main.sym.At), Sym: main.sym, Types: args}
	tc.loose = append(tc.loose, looseTree{tc.tree.Start, tc.traits, tc.print})
	return nil
}

func (tc *checker) warn(line int, msg string) *diag.Diagnostic {
	w := &diag.Diagnostic{Severity: diag.Warning, Kind: "Warning", Line: line, Msg: msg}
	tc.warnings = append(tc.warnings, w)
	return w
}
