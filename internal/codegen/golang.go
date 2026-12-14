// Package codegen — Go backend.
//
// EmitGo converts an IR program into Go source files. Together with the runtime and the
// companion files they are a main package that can be compiled with `go build`.
package codegen

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/core"
	"github.com/maggisk/rexlang/internal/ir"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// ---------------------------------------------------------------------------
// External builtins — companion file pattern
// ---------------------------------------------------------------------------

// CompanionModules returns the modules of which a program uses externals, so
// that it needs their companion files.
func CompanionModules(prog *ir.Program) []*symbol.Module {
	var modules []*symbol.Module
	for _, d := range prog.Decls {
		if ext, ok := d.(ir.DExternal); ok && !slices.Contains(modules, ext.Sym.Module) {
			modules = append(modules, ext.Sym.Module)
		}
	}
	return modules
}

// returnKind says how the result of a companion function becomes a Rex value:
// "maybe" for a pointer, "result" for a value and an error, "unit" for only an
// error, or "simple" if it is one already. For a Result with another error type
// than String, the companion constructs the Result itself.
func returnKind(ty types.Type) string {
	tc, ok := ty.(types.TCon)
	switch {
	case ok && tc.Sym.IsStd("Maybe", "Maybe"):
		return "maybe"
	case ok && tc.Sym.IsStd("Result", "Result") && isType(tc.Args[1], symbol.String):
		if isType(tc.Args[0], symbol.Unit) {
			return "unit"
		}
		return "result"
	}
	return "simple"
}

func isType(ty types.Type, s *symbol.Symbol) bool {
	tc, ok := ty.(types.TCon)
	return ok && tc.Sym == s
}

// mostNested is how long a list is at most that is written as cells in each other. That is the
// fastest way to make one. But Go takes very long to compile it if there are thousands, and
// Node.js runs out of stack. A longer one is made of an array when the program runs.
const mostNested = 32

// companionType returns the Go type that a companion function has for a Rex type. It only knows some:
// everything else is an any there.
func companionType(ty types.Type) string {
	if tc, ok := ty.(types.TCon); ok {
		switch tc.Sym {
		case symbol.Int:
			return "int64"
		case symbol.Float:
			return "float64"
		case symbol.String:
			return "string"
		case symbol.Bool:
			return "bool"
		case symbol.List:
			return "*RexList"
		}
	}
	return "any"
}

// GoSignature returns a Go function to start with for an external, or a variable if
// it is no function.
func GoSignature(d ir.DExternal) string {
	fi := analyzeGoExternal(d)
	result := companionType(fi.retType)
	inside := func(i int) string { return companionType(fi.retType.(types.TCon).Args[i]) }
	switch returnKind(fi.retType) {
	case "maybe":
		result = "*" + inside(0)
	case "unit":
		result = "error"
	case "result":
		result = "(" + inside(0) + ", error)"
	}
	if len(fi.params) == 0 {
		return fmt.Sprintf("var %s %s", CompanionName(d.Sym), companionType(fi.retType))
	}
	params := make([]string, len(fi.params))
	for i, p := range fi.params {
		params[i] = fmt.Sprintf("a%d %s", i+1, companionType(p))
	}
	return fmt.Sprintf("func %s(%s) %s {\n\tpanic(\"%s is not written yet\")\n}", CompanionName(d.Sym), strings.Join(params, ", "), result, d.Sym.Name)
}

// GoPackageClause returns the line that the companion files of a package start
// with.
func GoPackageClause(m *symbol.Module) string {
	if m.Package == "" {
		return "package main"
	}
	return "package " + identifier(m.Package)
}

// GoCode is what becomes of a program.
type GoCode struct {
	Main string
	// Externals has the functions between the program and its companion files. Only they mention
	// what is in there, so an error of Go in this file means that a companion function does not have
	// the right type. It is "" if there are none.
	Externals string
}

// EmitGo converts an IR program to Go source code.
func EmitGo(prog *ir.Program) (GoCode, error) {
	return newGoGen(false).emit(prog)
}

// EmitGoTests converts an IR program to Go source code with a test runner.
func EmitGoTests(prog *ir.Program) (GoCode, error) {
	return newGoGen(true).emit(prog)
}

// externalMark starts the comment in front of the code for an external.
const externalMark = "// external "

// ExternalAt returns the external that a line of GoCode.Externals belongs to, or nil.
func ExternalAt(code string, line int, prog *ir.Program) *ir.DExternal {
	lines := strings.Split(code, "\n")
	for _, text := range slices.Backward(lines[:min(max(line, 0), len(lines))]) {
		if name, ok := strings.CutPrefix(text, externalMark); ok {
			for _, d := range prog.Decls {
				if ext, ok := d.(ir.DExternal); ok && ext.Sym.Qualified() == name {
					return &ext
				}
			}
		}
	}
	return nil
}

func newGoGen(testMode bool) *goGen {
	return &goGen{
		buf:       &strings.Builder{},
		namer:     newNamer(),
		externals: map[*symbol.Symbol]*goExternal{},
		traits:    map[*symbol.Symbol]*goTrait{},
		impls:     map[*ir.Impl]string{},
		tuples:    map[int]bool{},
		testMode:  testMode,

		signatures: map[*symbol.Symbol]goSignature{},
		variables:  map[*symbol.Symbol]string{},
		mentions:   map[*symbol.Symbol]int{},
		inlined:    map[*symbol.Symbol]inlined{},
		constDicts: map[*symbol.Symbol]string{},
		isRead:     map[string]bool{},
		inAny:      map[*symbol.Symbol]string{},
		depthOf:    map[*symbol.Symbol]int{},
	}
}

// ---------------------------------------------------------------------------
// Generator state
// ---------------------------------------------------------------------------

// goExternal is the type of an external, split up.
type goExternal struct {
	params    []types.Type
	retType   types.Type
	isGeneral bool // it has type parameters
}

// goTrait describes the dictionaries of a trait: an interface with the methods. never is
// the dictionary of a type without values, if the program needs it.
type goTrait struct {
	goName string
	decl   ir.DTrait
	never  string
}

type goGen struct {
	buf         *strings.Builder
	indent      int
	tempCounter int

	*namer
	*goTypes
	externals map[*symbol.Symbol]*goExternal
	// hostCanWake says that a companion file can get something with which it can wake an actor, see canWake
	hostCanWake bool
	traits      map[*symbol.Symbol]*goTrait
	impls       map[*ir.Impl]string // the struct that is the dictionary of an impl
	constants   []ir.DConst
	data        []string     // the arrays rexData1, rexData2 and so on, see ir.CList in cexpr
	loops       []*loop      // those of the function that is being emitted which are around this place
	labels      int          // how many there are
	tuples      map[int]bool // the sizes of tuples that the program makes or takes apart

	signatures map[*symbol.Symbol]goSignature // of functions, externals and methods of dictionaries
	variables  map[*symbol.Symbol]string      // the types of variables and constants
	constDicts map[*symbol.Symbol]string      // dictionaries that need nothing: how to make them
	mentions   map[*symbol.Symbol]int         // how often expressions of the program mention something
	inlined    map[*symbol.Symbol]inlined     // local variables that do not exist, see isInlined
	isRead     map[string]bool                // local variables of the definition that is being emitted, see declared
	marks      []goMark                       // in its code
	inAny      map[*symbol.Symbol]string      // the variable that has the same value in an any, see define
	depth      int                            // how many functions are around this place
	depthOf    map[*symbol.Symbol]int         // of variables in inAny: how many are around them
	flow       *goFlow

	// test mode support
	testMode  bool
	testFuncs []testFuncInfo
}

type testFuncInfo struct {
	name     string
	funcName string // what the function is called, or "" if the test does not run
	skip     string // why it does not
}

// fresh returns a name for a part of a value that the program has no name for. Local variables of the
// program end with a number after a _.
func (g *goGen) fresh() string {
	g.tempCounter++
	return fmt.Sprintf("part%d", g.tempCounter)
}

// ---------------------------------------------------------------------------
// Output helpers
// ---------------------------------------------------------------------------

// w writes a line.
func (g *goGen) w(format string, args ...any) {
	for i := 0; i < g.indent; i++ {
		g.buf.WriteByte('\t')
	}
	fmt.Fprintf(g.buf, format, args...)
	g.buf.WriteByte('\n')
}

// ---------------------------------------------------------------------------
// Main emit
// ---------------------------------------------------------------------------

func (g *goGen) emit(prog *ir.Program) (GoCode, error) {
	if err := checkPublicTypes(Types(prog)); err != nil {
		return GoCode{}, err
	}
	// Phase 1: analyze
	g.analyze(prog)

	// Phase 2: emit
	out := &strings.Builder{}

	out.WriteString("package main\n\n") // the runtime has all imports

	// Emit type definitions (ADTs, records, tuples)
	out.WriteString(g.goTypes.emit(Types(prog)))

	externals := &strings.Builder{}
	g.buf = externals
	g.emitExternals(prog)
	g.buf = out
	for _, d := range prog.Decls {
		switch d := d.(type) {
		case ir.DTrait:
			g.emitTrait(g.traits[d.Sym])
		case ir.DImpl:
			g.emitImpl(d.Impl)
		case ir.DFuncs:
			g.emitFuncs(&d.FuncGroup)
		case ir.DDict:
			if g.constDicts[d.Sym] == "" {
				g.w("var %s %s = %s", g.names[d.Sym], g.dictType(d.Trait), g.newDict(d.DictDef))
			}
		case ir.DTest:
			if g.testMode && d.Skip == "" {
				g.emitDTest(d)
			}
		}
	}
	g.emitConstants()
	g.w("\nconst rexHostCanWake = %t", g.hostCanWake)
	for i, array := range g.data {
		g.w("\nvar rexData%d = %s", i+1, array)
	}
	maps.Copy(g.tuples, tupleSizes(prog.Tree.Modules)) // the rest of the program may not mention some
	for _, size := range slices.Sorted(maps.Keys(g.tuples)) {
		if size > 4 { // the runtime has the others
			fmt.Fprintf(out, "\ntype %s struct{ %s any }\n", goTupleName(size), strings.Join(tupleFields(size), ", "))
		}
	}

	if g.testMode {
		g.w("\nfunc main() {\n\trexTests(rexInit, []rexTest{")
		for _, tf := range g.testFuncs {
			g.w("\t\t{%q, %s, %q},", tf.name, cmp.Or(tf.funcName, "nil"), tf.skip)
		}
		g.w("\t})\n}")
	} else {
		code := g.call(*prog.Start, []string{"rexArgs()"}, g.signature(*prog.Start))
		g.w("\nfunc main() { rexMain(rexInit, func() int64 { return %s }) }", code.as("int64"))
	}

	code := GoCode{Main: out.String()}
	if externals.Len() > 0 {
		code.Externals = "package main\n\n" + externals.String()
	}
	return code, nil
}

// ---------------------------------------------------------------------------
// Phase 1: Analyze
// ---------------------------------------------------------------------------

func (g *goGen) analyze(prog *ir.Program) {
	ir.Mentions(prog, func(s *symbol.Symbol) { g.mentions[s]++ })
	// Companion files decide what their functions and types are called, so those
	// names come first
	for _, d := range prog.Decls {
		if ext, ok := d.(ir.DExternal); ok {
			g.taken[CompanionName(ext.Sym)] = true
		}
	}
	g.goTypes = newGoTypes(Types(prog), g.goTypeNames(Types(prog)))
	for _, d := range prog.Decls { // the types of functions mention those of dictionaries
		if d, ok := d.(ir.DTrait); ok {
			g.traits[d.Sym] = &goTrait{goName: g.unique("rexTrait_" + identifier(d.Sym.Name)), decl: d}
		}
	}
	for _, d := range prog.Decls {
		switch d := d.(type) {
		case ir.DConst:
			if d.Sym.Name != "_" {
				g.global(d.Sym, goDefinitionName(d.Sym))
				g.variables[d.Sym] = g.goType(d.Scheme.Ty)
			}
			g.constants = append(g.constants, d)

		case ir.DFuncs:
			for _, f := range d.Funcs {
				if f.Impl != nil {
					g.global(f.Sym, "rexImpl_"+implName(f.Impl.Decl.Trait, f.Impl.Decl.Target, f.Method))
				} else {
					g.global(f.Sym, goDefinitionName(f.Sym))
				}
			}

		case ir.DTrait:
			for _, m := range d.Methods {
				g.signatures[m.Sym] = g.methodSignature(m)
			}

		case ir.DImpl:
			g.impls[d.Impl] = g.unique(fmt.Sprintf("rexDict_%s_%s", identifier(d.Decl.Trait.Name), identifier(d.Decl.Target.String())))

		case ir.DDict:
			if d.Type == symbol.Never {
				g.traits[d.Trait].never = g.unique("rexDict_" + identifier(d.Trait.Name) + "_of_nothing")
			}
			if len(d.Needs) == 0 {
				g.constDicts[d.Sym] = g.newDict(d.DictDef)
			} else {
				g.global(d.Sym, "rexDict_"+identifier(d.Sym.Name)+"_of")
			}

		case ir.DExternal:
			g.global(d.Sym, goDefinitionName(d.Sym))
			e := analyzeGoExternal(d)
			g.externals[d.Sym] = e
			g.variables[d.Sym] = g.goType(d.Scheme.Ty)
			g.signatures[d.Sym] = g.signatureOf(nil, d.Scheme.Ty, len(e.params))

		case ir.DTest:
			if g.testMode {
				test := testFuncInfo{name: d.Name, skip: d.Skip}
				if d.Skip == "" {
					test.funcName = fmt.Sprintf("rex_test_%d", len(g.testFuncs))
				}
				g.testFuncs = append(g.testFuncs, test)
			}
		}
	}
	for external := range g.externals {
		g.hostCanWake = g.hostCanWake || g.canWake(external)
	}
	g.flow = newGoFlow(prog, g.goTypes, g.signature)
	for _, d := range prog.Decls {
		if d, ok := d.(ir.DFuncs); ok {
			for _, f := range d.Funcs {
				g.declare(f)
			}
		}
	}
}

func analyzeGoExternal(d ir.DExternal) *goExternal {
	e := &goExternal{retType: d.Scheme.Ty, isGeneral: len(d.Scheme.Params) > 0}
	for {
		param, result, ok := types.SplitFun(e.retType)
		if !ok {
			return e
		}
		e.params = append(e.params, param)
		e.retType = result
	}
}

// ---------------------------------------------------------------------------
// Type definitions
// ---------------------------------------------------------------------------

// Types returns the types of a program.
func Types(prog *ir.Program) []ir.DType {
	var types []ir.DType
	for _, d := range prog.Decls {
		if t, ok := d.(ir.DType); ok {
			types = append(types, t)
		}
	}
	return types
}

// tupleFields returns the names of the fields of a tuple.
func tupleFields(size int) []string {
	fields := make([]string, size)
	for i := range fields {
		fields[i] = fmt.Sprintf("F%d", i)
	}
	return fields
}

// tupleSizes returns the sizes of the tuples that companion files can get to see: those in
// the externals and types of some modules.
func tupleSizes(modules []*core.Module) map[int]bool {
	sizes := map[int]bool{}
	var look func(types.Type)
	look = func(ty types.Type) {
		con, _ := ty.(types.TCon)
		if con.Sym == symbol.Tuple {
			sizes[len(con.Args)] = true
		}
		for _, arg := range con.Args {
			look(arg)
		}
	}
	for _, m := range modules {
		for _, e := range m.Externals {
			look(e.Scheme.Ty)
		}
		for _, t := range m.Types {
			for _, c := range t.Ctors {
				for _, arg := range c.Args {
					look(arg)
				}
			}
		}
	}
	return sizes
}

// ---------------------------------------------------------------------------
// Dictionaries
// ---------------------------------------------------------------------------

// dictType returns the Go type of the dictionaries of a trait.
func (g *goGen) dictType(trait *symbol.Symbol) string {
	if trait == symbol.Num {
		return "rexNum"
	}
	return g.traits[trait].goName
}

// goMethodName returns what a method of a trait is called in the interface.
func goMethodName(method *symbol.Symbol) string { return "m_" + identifier(method.Name) }

// methodSignature returns the type of a method of a dictionary.
func (g *goGen) methodSignature(m ir.MethodSlot) goSignature {
	return g.signatureOf(m.Scheme.Constraints[1:], m.Scheme.Ty, m.Params)
}

// named returns the parameters and the result of a function, and names for what it gets.
func (s goSignature) named() (head string, dicts, args []string) {
	var list []string
	for i, ty := range s.dicts {
		dicts = append(dicts, fmt.Sprintf("d%d", i))
		list = append(list, dicts[i]+" "+ty)
	}
	for i, ty := range s.params {
		args = append(args, fmt.Sprintf("a%d", i))
		list = append(list, args[i]+" "+ty)
	}
	return fmt.Sprintf("(%s) %s", strings.Join(list, ", "), s.result), dicts, args
}

// emitTrait emits the interface of a trait's dictionaries, and the dictionary of a type
// without values.
func (g *goGen) emitTrait(t *goTrait) {
	g.w("type %s interface {", t.goName)
	for _, m := range t.decl.Methods {
		head, _, _ := g.signatures[m.Sym].named()
		g.w("\t%s%s", goMethodName(m.Sym), head)
	}
	g.w("}\n")
	if t.never == "" {
		return
	}
	g.w("type %s struct{}\n", t.never)
	for _, m := range t.decl.Methods {
		head, _, _ := g.signatures[m.Sym].named()
		stop := fmt.Sprintf("panic(rex_fail(%q))", noValueMessage(m.Sym))
		if m.Params == 0 { // mentioning it is no call yet
			stop = fmt.Sprintf("return func(any) any { %s }", stop)
		}
		g.w("func (%s) %s%s { %s }", t.never, goMethodName(m.Sym), head, stop)
	}
	g.w("")
}

// noValueMessage says what went wrong if a method runs for a type that has no values. That
// takes a value which cannot exist.
func noValueMessage(method *symbol.Symbol) string {
	return fmt.Sprintf("%s was called for a value of a type that has none", method.Name)
}

// emitImpl emits the struct that is the dictionary of an impl. It holds what the impl needs. Its
// methods have the types that the trait says, and call the functions of the impl, which know more.
func (g *goGen) emitImpl(impl *ir.Impl) {
	g.w("type %s struct {", g.impls[impl])
	needs := make([]string, len(impl.Decl.Scheme.Constraints))
	for i, c := range impl.Decl.Scheme.Constraints {
		needs[i] = fmt.Sprintf("d.n%d", i)
		g.w("\tn%d %s", i, g.dictType(c.Trait))
	}
	g.w("}\n")
	for i, m := range g.traits[impl.Decl.Trait].decl.Methods {
		method, f := g.signatures[m.Sym], g.signatures[impl.Methods[i]]
		head, dicts, args := method.named()
		for j := range args {
			args[j] = goValue{args[j], method.params[j]}.as(f.params[j])
		}
		var more []string // what the function gets one by one after that
		for j, ty := range f.params[m.Params:] {
			more = append(more, fmt.Sprintf("more%d", j))
			args = append(args, goValue{more[j], goAny}.as(ty))
		}
		call := goValue{fmt.Sprintf("%s(%s)", g.names[impl.Methods[i]], strings.Join(slices.Concat(needs, dicts, args), ", ")), f.result}
		g.w("func (d %s) %s%s { return %s }", g.impls[impl], goMethodName(m.Sym), head, goLambda(more, call).as(method.result))
	}
	g.w("")
}

// newDict returns an expression that makes a dictionary.
func (g *goGen) newDict(d ir.DictDef) string {
	if d.Impl == nil {
		switch d.Type {
		case symbol.Int:
			return "rexIntNum{}"
		case symbol.Float:
			return "rexFloatNum{}"
		}
		return g.traits[d.Trait].never + "{}"
	}
	needs := make([]string, len(d.Needs))
	for i, n := range d.Needs {
		needs[i] = g.dict(n)
	}
	return fmt.Sprintf("%s{%s}", g.impls[d.Impl], strings.Join(needs, ", "))
}

// dict returns a dictionary. One that needs nothing is an empty struct, so making it costs nothing. If
// a function is inlined that gets it, Go knows which methods it has.
func (g *goGen) dict(d *symbol.Symbol) string {
	if made := g.constDicts[d]; made != "" {
		return made
	}
	if name := g.names[d]; name != "" {
		g.isRead[name] = true
		return name
	}
	return g.read(d)
}

// ---------------------------------------------------------------------------
// Declarations
// ---------------------------------------------------------------------------

// emitConstants emits the constants, and a function that gives them their values in the
// order of the program. If they were initialized where they are declared, Go would work out
// an order itself, without knowing which methods a dictionary leads to.
func (g *goGen) emitConstants() {
	for _, c := range g.constants {
		if c.Sym.Name != "_" {
			g.w("var %s %s", g.names[c.Sym], g.variables[c.Sym])
		}
	}
	// Go takes long to compile a very large function
	const inOne = 100
	parts := 0
	for ; parts*inOne < len(g.constants); parts++ {
		g.w("\nfunc rexInit%d() {", parts)
		g.indent++
		g.emitAssignments(g.constants[parts*inOne : min((parts+1)*inOne, len(g.constants))])
		g.indent--
		g.w("}")
	}
	g.w("\nfunc rexInit() {")
	if g.hasExternalConstants() {
		g.w("\trexInitExternals()")
	}
	for i := range parts {
		g.w("\trexInit%d()", i)
	}
	g.w("}")
}

// emitAssignments works out some constants.
func (g *goGen) emitAssignments(constants []ir.DConst) {
	for _, c := range constants {
		to := goDest{}
		if c.Sym.Name != "_" {
			to = assignTo(g.names[c.Sym], g.variables[c.Sym])
		}
		g.definition(func() {
			if isSimple(c.Body) {
				g.emitExpr(c.Body, to)
				return
			}
			g.w("{")
			g.indent++
			g.emitExpr(c.Body, to)
			g.indent--
			g.w("}")
		})
	}
}

// isSimple reports whether an expression is one expression in Go.
func isSimple(expr ir.Expr) bool {
	e, isComplex := expr.(ir.EComplex)
	_, isAtom := expr.(ir.EAtom)
	return isAtom || isComplex && !takesStatements(e.C)
}

func (g *goGen) emitDTest(d ir.DTest) {
	i := slices.IndexFunc(g.testFuncs, func(t testFuncInfo) bool { return t.name == d.Name })
	g.w("func %s() {", g.testFuncs[i].funcName)
	g.indent++
	g.definition(func() { g.emitExpr(d.Body, goDest{}) })
	g.indent--
	g.w("}\n")
}

// emitExternals emits what is between the program and its companion files.
func (g *goGen) emitExternals(prog *ir.Program) {
	var constants []*symbol.Symbol
	for _, d := range prog.Decls {
		if d, ok := d.(ir.DExternal); ok {
			if len(g.externals[d.Sym].params) == 0 {
				constants = append(constants, d.Sym)
			} else {
				g.emitDExternal(d.Sym)
			}
		}
	}
	if len(constants) == 0 {
		return
	}
	for _, sym := range constants {
		g.w("var %s %s", g.names[sym], g.variables[sym])
	}
	// Not where they are declared, because a value of the wrong type has to end the program like any failure
	g.w("\nfunc rexInitExternals() {")
	for _, sym := range constants {
		g.w("%s%s", externalMark, sym.Qualified())
		g.w("\t%s = %s", g.names[sym], fromCompanion(CompanionName(sym), g.variables[sym], sym))
	}
	g.w("}")
}

func (g *goGen) hasExternalConstants() bool {
	for _, e := range g.externals {
		if len(e.params) == 0 {
			return true
		}
	}
	return false
}

// emitDExternal emits a function that takes and returns values as the program has them, and calls the
// one in the companion file.
func (g *goGen) emitDExternal(sym *symbol.Symbol) {
	e, s, name := g.externals[sym], g.signatures[sym], CompanionName(sym)
	g.w("%s%s", externalMark, sym.Qualified())
	head, _, args := s.named()
	for i, p := range e.params {
		if ty := companionType(p); ty != s.params[i] { // it sees an any, whatever the type is here
			args[i] = fmt.Sprintf("%s(%s)", ty, args[i])
		}
	}
	call := fmt.Sprintf("%s(%s)", name, strings.Join(args, ", "))
	g.w("func %s%s {", g.names[sym], head)
	if g.entersHost(sym) {
		g.w("\tdefer rexEnterHost()()")
	}
	switch returnKind(e.retType) {
	case "maybe":
		g.w("\tval := %s", call)
		g.w("\tif val == nil { return Rex_Maybe_Nothing{} }")
		g.w("\treturn Rex_Maybe_Just{F0: *val}")
	case "unit":
		g.w("\terr := %s", call)
		g.w("\tif err != nil { return Rex_Result_Err{F0: err.Error()} }")
		g.w("\treturn Rex_Result_Ok{F0: nil}")
	case "result":
		g.w("\tval, err := %s", call)
		g.w("\tif err != nil { return Rex_Result_Err{F0: err.Error()} }")
		g.w("\treturn Rex_Result_Ok{F0: val}")
	default:
		if isType(e.retType, symbol.Unit) { // whatever it returns, the program gets ()
			g.w("\t%s", call)
			g.w("\treturn nil")
		} else {
			g.w("\treturn %s", fromCompanion(call, s.result, sym))
		}
	}
	g.w("}\n")
}

// entersHost reports whether a function of the program can run while a companion function does, so that it is no
// actor (rule 15 in docs/actors-spec.md).
func (g *goGen) entersHost(external *symbol.Symbol) bool {
	m := external.Module
	switch {
	case m.Package != symbol.StdPackage:
		return g.hostCanWake // one function can have kept what another one got
	case m.IsStd("Process") || m.IsStd("Result"):
		return false // they are a part of the language, and only look like companion functions
	}
	return slices.ContainsFunc(g.externals[external].params, func(p types.Type) bool { return g.holds(p, isFunction, nil) })
}

func isFunction(ty types.TCon) bool { return ty.Sym == symbol.Fun }

// canWake reports whether the companion function of an external can get something from the program with which it can
// wake an actor, whenever it likes. That is a function, or the address of an actor, or something of which it does not know what
// it is. If it gives back a function or something like that, it can get one through that.
func (g *goGen) canWake(external *symbol.Symbol) bool {
	if external.Module.Package == symbol.StdPackage {
		return false // these keep nothing. The handler of Std:Http.Server counts in rexAwake
	}
	wakes := func(ty types.TCon) bool { return ty.Sym == symbol.Fun || ty.Sym.IsStd("Process", "Pid") }
	e := g.externals[external]
	return e.isGeneral || slices.ContainsFunc(append(slices.Clip(e.params), e.retType), func(ty types.Type) bool { return g.holds(ty, wakes, nil) })
}

// holds reports whether a value of a type can have something in it for which is returns true and that somebody can
// take out who knows the type. inside has the types that this one is in.
func (g *goGen) holds(ty types.Type, is func(types.TCon) bool, inside []*symbol.Symbol) bool {
	con, isKnown := ty.(types.TCon)
	holds := func(part types.Type) bool { return g.holds(part, is, inside) }
	if isKnown && is(con) || slices.ContainsFunc(con.Args, holds) {
		return true
	}
	declared := g.of[con.Sym]
	if declared == nil || slices.Contains(inside, con.Sym) {
		return false
	}
	inside = append(inside, con.Sym)
	return slices.ContainsFunc(declared.decl.Ctors, func(c *core.Ctor) bool { return slices.ContainsFunc(c.Args, holds) })
}

// fromCompanion returns what the companion function of an external gives as a value of a Go type. It can have
// that type already, or be an any or a struct.
func fromCompanion(value, ty string, of *symbol.Symbol) string {
	switch ty {
	case goAny, "int64", "string", "bool", goList: // it has to have this type
		return value
	case "float64": // it can be a product, see binop
		return "float64(" + value + ")"
	}
	return fmt.Sprintf("rexFromGo[%s](%s, %q)", ty, value, of.Qualified())
}
