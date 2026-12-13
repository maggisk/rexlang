// Package codegen — Go backend.
//
// EmitGo converts an IR program into a Go source file. The output is a
// standalone main package that can be compiled with `go build`.
package codegen

import (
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

// unboxedType returns the Go type of the values of a Rex type, if there is one for all, and
// otherwise "any". Go's operators need it, and companion functions get and return it.
func unboxedType(ty types.Type) string {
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
	result := unboxedType(fi.retType)
	inside := func(i int) string { return unboxedType(fi.retType.(types.TCon).Args[i]) }
	switch returnKind(fi.retType) {
	case "maybe":
		result = "*" + inside(0)
	case "unit":
		result = "error"
	case "result":
		result = "(" + inside(0) + ", error)"
	}
	if len(fi.params) == 0 {
		return fmt.Sprintf("var %s %s", CompanionName(d.Sym), unboxedType(fi.retType))
	}
	params := make([]string, len(fi.params))
	for i, p := range fi.params {
		params[i] = fmt.Sprintf("a%d %s", i+1, unboxedType(p))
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

// EmitGo converts an IR program to Go source code.
func EmitGo(prog *ir.Program) (string, error) {
	return newGoGen(false).emit(prog)
}

// EmitGoTests converts an IR program to Go source code with a test runner.
func EmitGoTests(prog *ir.Program) (string, error) {
	return newGoGen(true).emit(prog)
}

func newGoGen(testMode bool) *goGen {
	return &goGen{
		buf:       &strings.Builder{},
		namer:     newNamer(),
		funcs:     map[*symbol.Symbol]*ir.Func{},
		externals: map[*symbol.Symbol]*goExternal{},
		ctors:     map[*symbol.Symbol]*goCtorInfo{},
		records:   map[*symbol.Symbol]*goRecordInfo{},
		traits:    map[*symbol.Symbol]*goTrait{},
		impls:     map[*ir.Impl]string{},
		tuples:    map[int]bool{},
		testMode:  testMode,
	}
}

// ---------------------------------------------------------------------------
// Generator state
// ---------------------------------------------------------------------------

// goExternal is the type of an external, split up.
type goExternal struct {
	params  []types.Type
	retType types.Type
}

// goCtorInfo describes a constructor of a type that is not a record.
type goCtorInfo struct {
	goName string // of the struct
}

type goRecordInfo struct {
	goName string
	fields []string // as in Rex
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
	funcs     map[*symbol.Symbol]*ir.Func // at top level
	externals map[*symbol.Symbol]*goExternal
	typeNames map[*symbol.Symbol]goTypeNames   // of types with constructors and records
	ctors     map[*symbol.Symbol]*goCtorInfo   // but not those of records
	records   map[*symbol.Symbol]*goRecordInfo // by the type
	traits    map[*symbol.Symbol]*goTrait
	impls     map[*ir.Impl]string // the struct that is the dictionary of an impl
	constants []ir.DConst
	loops     []*loop      // those of the function that is being emitted which are around this place
	labels    int          // how many there are
	tuples    map[int]bool // the sizes of tuples that the program makes or takes apart

	// test mode support
	testMode  bool
	testFuncs []testFuncInfo
}

type testFuncInfo struct {
	name     string
	funcName string // Go function name
}

func (g *goGen) fresh() string {
	g.tempCounter++
	return fmt.Sprintf("_t%d", g.tempCounter)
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

func (g *goGen) emit(prog *ir.Program) (string, error) {
	if err := checkPublicTypes(Types(prog)); err != nil {
		return "", err
	}
	// Phase 1: analyze
	g.analyze(prog)

	// Phase 2: emit
	out := &strings.Builder{}

	// Emit package + imports (minimal — runtime.go has the heavy imports)
	out.WriteString("package main\n\n")
	if g.testMode && len(g.testFuncs) > 0 {
		out.WriteString("import (\n\t\"fmt\"\n\t\"os\"\n\t\"strings\"\n)\n\n")
	} else {
		out.WriteString("import (\n\t\"fmt\"\n\t\"os\"\n)\n\n")
	}

	// Emit type definitions (ADTs, records, tuples)
	out.WriteString(emitGoTypes(Types(prog), g.typeNames))
	out.WriteString(g.emitTypeNames(Types(prog)))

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
			g.w("var %s %s = %s", g.names[d.Sym], g.dictType(d.Trait), g.newDict(d.DictDef))
		case ir.DExternal:
			g.emitDExternal(d.Sym)
		case ir.DTest:
			if g.testMode {
				g.emitDTest(d)
			}
		}
	}
	g.emitConstants()
	maps.Copy(g.tuples, tupleSizes(prog.Tree.Modules)) // the rest of the program may not mention some
	for _, size := range slices.Sorted(maps.Keys(g.tuples)) {
		if size > 4 { // the runtime has the others
			fields := tupleFields(size)
			fmt.Fprintf(out, "\ntype Tuple%d struct{ %s any }\n\nfunc (t Tuple%d) rexItems() []any { return []any{t.%s} }\n",
				size, strings.Join(fields, ", "), size, strings.Join(fields, ", t."))
		}
	}

	// Emit Go main()
	if g.testMode {
		g.emitTestMain(out)
	} else {
		out.WriteString("\nfunc main() {\n")
		out.WriteString("\tdefer func() {\n")
		out.WriteString("\t\tif r := recover(); r != nil {\n")
		out.WriteString("\t\t\tfmt.Fprintln(os.Stderr, r)\n")
		out.WriteString("\t\t\tos.Exit(1)\n")
		out.WriteString("\t\t}\n")
		out.WriteString("\t}()\n")
		out.WriteString("\trexInit()\n")
		fmt.Fprintf(out, "\tos.Exit(int(%s.(int64)))\n", g.callStr(*prog.Start, []string{"rexArgs()"}))
		out.WriteString("}\n")
	}

	return out.String(), nil
}

func (g *goGen) emitTestMain(out *strings.Builder) {
	out.WriteString("\nfunc main() {\n")
	out.WriteString("\tfunc() {\n")
	out.WriteString("\t\tdefer func() {\n")
	out.WriteString("\t\t\tif r := recover(); r != nil {\n")
	out.WriteString("\t\t\t\tfmt.Fprintf(os.Stderr, \"FAIL: the tests did not start — %v\\n\", r)\n")
	out.WriteString("\t\t\t\tos.Exit(1)\n")
	out.WriteString("\t\t\t}\n")
	out.WriteString("\t\t}()\n")
	out.WriteString("\t\trexInit()\n")
	out.WriteString("\t}()\n")
	if len(g.testFuncs) == 0 {
		out.WriteString("\tfmt.Println(\"0 passed, 0 failed\")\n")
		out.WriteString("}\n")
		return
	}
	out.WriteString("\tvar only string\n")
	out.WriteString("\tif len(os.Args) > 1 { only = os.Args[1] }\n")
	out.WriteString("\tpassed, failed, skipped := 0, 0, 0\n")
	for _, tf := range g.testFuncs {
		fmt.Fprintf(out, "\tif only != \"\" && !strings.Contains(%q, only) {\n", tf.name)
		fmt.Fprintf(out, "\t\tskipped++\n")
		fmt.Fprintf(out, "\t} else {\n")
		fmt.Fprintf(out, "\t\tfunc() {\n")
		fmt.Fprintf(out, "\t\t\tdefer func() {\n")
		fmt.Fprintf(out, "\t\t\t\tif r := recover(); r != nil {\n")
		fmt.Fprintf(out, "\t\t\t\t\tfmt.Fprintf(os.Stderr, \"FAIL: %%s — %%v\\n\", %q, r)\n", tf.name)
		fmt.Fprintf(out, "\t\t\t\t\tfailed++\n")
		fmt.Fprintf(out, "\t\t\t\t}\n")
		fmt.Fprintf(out, "\t\t\t}()\n")
		fmt.Fprintf(out, "\t\t\t%s()\n", tf.funcName)
		fmt.Fprintf(out, "\t\t\tpassed++\n")
		fmt.Fprintf(out, "\t\t}()\n")
		fmt.Fprintf(out, "\t}\n")
	}
	out.WriteString("\tfmt.Printf(\"%d passed, %d failed\", passed, failed)\n")
	out.WriteString("\tif skipped > 0 { fmt.Printf(\", %d skipped\", skipped) }\n")
	out.WriteString("\tfmt.Println()\n")
	out.WriteString("\tif failed > 0 { os.Exit(1) }\n")
	out.WriteString("}\n")
}

// ---------------------------------------------------------------------------
// Phase 1: Analyze
// ---------------------------------------------------------------------------

func (g *goGen) analyze(prog *ir.Program) {
	// Companion files decide what their functions and types are called, so those
	// names come first
	for _, d := range prog.Decls {
		if ext, ok := d.(ir.DExternal); ok {
			g.taken[CompanionName(ext.Sym)] = true
		}
	}
	g.typeNames = g.goTypeNames(Types(prog))
	for _, d := range prog.Decls {
		switch d := d.(type) {
		case ir.DConst:
			if d.Sym.Name != "_" {
				g.global(d.Sym, goDefinitionName(d.Sym))
			}
			g.constants = append(g.constants, d)

		case ir.DFuncs:
			for _, f := range d.Funcs {
				if f.Impl != nil {
					g.global(f.Sym, implName(f.Impl.Decl.Trait, f.Impl.Decl.Target, f.Method))
				} else {
					g.global(f.Sym, goDefinitionName(f.Sym))
				}
				g.funcs[f.Sym] = f
			}

		case ir.DType:
			names := g.typeNames[d.Sym]
			if d.Record != nil {
				g.records[d.Sym] = &goRecordInfo{goName: names.name, fields: d.Fields}
			}
			for i, c := range d.Ctors {
				g.ctors[c.Sym] = &goCtorInfo{goName: names.ctors[i]}
			}

		case ir.DTrait:
			g.traits[d.Sym] = &goTrait{goName: g.unique("trait_" + identifier(d.Sym.Name)), decl: d}

		case ir.DImpl:
			g.impls[d.Impl] = g.unique(fmt.Sprintf("dict_%s_%s", identifier(d.Decl.Trait.Name), identifier(d.Decl.Target.String())))

		case ir.DDict:
			g.global(d.Sym, "dict_"+identifier(d.Sym.Name)+"_of")
			if d.Type == symbol.Never {
				g.traits[d.Trait].never = g.unique("dict_" + identifier(d.Trait.Name) + "_of_nothing")
			}

		case ir.DExternal:
			g.global(d.Sym, goDefinitionName(d.Sym))
			g.externals[d.Sym] = analyzeGoExternal(d)

		case ir.DTest:
			if g.testMode {
				g.testFuncs = append(g.testFuncs, testFuncInfo{
					name:     d.Name,
					funcName: fmt.Sprintf("rex_test_%d", len(g.testFuncs)),
				})
			}
		}
	}
}

func analyzeGoExternal(d ir.DExternal) *goExternal {
	e := &goExternal{retType: d.Scheme.Ty}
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

// emitGoTypes returns the Go types for types of Rex. nameOf says what to call
// them.
func emitGoTypes(types []ir.DType, names map[*symbol.Symbol]goTypeNames) string {
	var b strings.Builder
	for _, t := range types {
		if t.Record != nil {
			continue
		}
		iface := names[t.Sym].name
		fmt.Fprintf(&b, "type %s interface{ tag%s() int }\n\n", iface, iface)
		for tag, ctor := range t.Ctors {
			structName := names[t.Sym].ctors[tag]
			if ctor.Args == 0 {
				fmt.Fprintf(&b, "type %s struct{}\n", structName)
			} else {
				fmt.Fprintf(&b, "type %s struct {\n", structName)
				for i := range ctor.Args {
					fmt.Fprintf(&b, "\tF%d any\n", i)
				}
				b.WriteString("}\n")
			}
			fmt.Fprintf(&b, "func (%s) tag%s() int { return %d }\n\n", structName, iface, tag)
		}
	}
	for _, t := range types {
		if t.Record == nil {
			continue
		}
		fmt.Fprintf(&b, "type %s struct {\n", names[t.Sym].name)
		for _, field := range t.Fields {
			fmt.Fprintf(&b, "\t%s any\n", goFieldName(field))
		}
		b.WriteString("}\n\n")
	}
	return b.String()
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

// emitTypeNames gives values a method that returns what their constructor is
// called in Rex, for showing them.
func (g *goGen) emitTypeNames(types []ir.DType) string {
	var b strings.Builder
	name := func(goName string, s *symbol.Symbol) {
		fmt.Fprintf(&b, "func (%s) rexName() string { return %q }\n", goName, s.Name)
	}
	for _, t := range types {
		names := g.typeNames[t.Sym]
		if t.Record != nil {
			name(names.name, t.Sym)
		}
		for i, c := range t.Ctors {
			name(names.ctors[i], c.Sym)
		}
	}
	return b.String() + "\n"
}

// ---------------------------------------------------------------------------
// Runtime helpers
// ---------------------------------------------------------------------------

// RuntimeSource returns the static Go runtime extracted to every build directory.
func RuntimeSource() string {
	return runtimeSource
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

// methodParams returns the parameters of a method of a dictionary, and their names.
func (g *goGen) methodParams(m ir.MethodSlot) (params string, dicts, args []string) {
	var list []string
	for i, c := range m.Scheme.Constraints[1:] {
		dicts = append(dicts, fmt.Sprintf("d%d", i))
		list = append(list, dicts[i]+" "+g.dictType(c.Trait))
	}
	for i := range m.Params {
		args = append(args, fmt.Sprintf("a%d", i))
		list = append(list, args[i]+" any")
	}
	return strings.Join(list, ", "), dicts, args
}

// emitTrait emits the interface of a trait's dictionaries, and the dictionary of a type
// without values.
func (g *goGen) emitTrait(t *goTrait) {
	g.w("type %s interface {", t.goName)
	for _, m := range t.decl.Methods {
		params, _, _ := g.methodParams(m)
		g.w("\t%s(%s) any", goMethodName(m.Sym), params)
	}
	g.w("}\n")
	if t.never == "" {
		return
	}
	g.w("type %s struct{}\n", t.never)
	for _, m := range t.decl.Methods {
		params, _, _ := g.methodParams(m)
		stop := fmt.Sprintf("panic(%q)", noValueMessage(m.Sym))
		if m.Params == 0 { // mentioning it is no call yet
			stop = fmt.Sprintf("return func(any) any { %s }", stop)
		}
		g.w("func (%s) %s(%s) any { %s }", t.never, goMethodName(m.Sym), params, stop)
	}
	g.w("")
}

// noValueMessage says what went wrong if a method runs for a type that has no values. That
// takes a value which cannot exist.
func noValueMessage(method *symbol.Symbol) string {
	return fmt.Sprintf("%s was called for a value of a type that has none", method.Name)
}

// emitImpl emits the struct that is the dictionary of an impl. It holds what the impl needs.
func (g *goGen) emitImpl(impl *ir.Impl) {
	g.w("type %s struct {", g.impls[impl])
	needs := make([]string, len(impl.Decl.Scheme.Constraints))
	for i, c := range impl.Decl.Scheme.Constraints {
		needs[i] = fmt.Sprintf("d.n%d", i)
		g.w("\tn%d %s", i, g.dictType(c.Trait))
	}
	g.w("}\n")
	for i, m := range g.traits[impl.Decl.Trait].decl.Methods {
		params, dicts, args := g.methodParams(m)
		f := g.funcs[impl.Methods[i]]
		g.w("func (d %s) %s(%s) any { return %s }", g.impls[impl], goMethodName(m.Sym), params,
			goPartial(g.names[f.Sym], slices.Concat(needs, dicts, args), len(f.Params)-m.Params))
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

// dict returns the name of a dictionary.
func (g *goGen) dict(d *symbol.Symbol) string {
	if name := g.names[d]; name != "" {
		return name
	}
	return g.local(d)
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
			g.w("var %s any", g.names[c.Sym])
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
	for i := range parts {
		g.w("\trexInit%d()", i)
	}
	g.w("}")
}

// emitAssignments works out some constants.
func (g *goGen) emitAssignments(constants []ir.DConst) {
	for _, c := range constants {
		g.startFunction()
		to := goDest{}
		if c.Sym.Name != "_" {
			to = assignTo(g.names[c.Sym])
		}
		if isSimple(c.Body) {
			g.emitExpr(c.Body, to)
			continue
		}
		g.w("{")
		g.indent++
		g.emitExpr(c.Body, to)
		g.indent--
		g.w("}")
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
	g.startFunction()
	g.emitExpr(d.Body, goDest{})
	g.indent--
	g.w("}\n")
}

// emitDExternal emits a function that takes and returns values of Rex, and calls the one in
// the companion file.
func (g *goGen) emitDExternal(sym *symbol.Symbol) {
	fi := g.externals[sym]
	goName := g.names[sym]
	compName := CompanionName(sym)

	if len(fi.params) == 0 {
		// Zero-arity: variable
		fmt.Fprintf(g.buf, "var %s any = %s\n\n", goName, compName)
		return
	}

	// Determine wrapper pattern from return type
	rk := returnKind(fi.retType)

	// Emit function signature: func rex_Name(p0 any, p1 any, ...) any {
	fmt.Fprintf(g.buf, "func %s(", goName)
	for i := range fi.params {
		if i > 0 {
			g.buf.WriteString(", ")
		}
		fmt.Fprintf(g.buf, "p%d any", i)
	}
	g.buf.WriteString(") any {\n")

	// Build companion call arguments with type assertions
	var callArgs strings.Builder
	for i, p := range fi.params {
		if i > 0 {
			callArgs.WriteString(", ")
		}
		goTy := unboxedType(p)
		if goTy == "any" {
			fmt.Fprintf(&callArgs, "p%d", i)
		} else {
			fmt.Fprintf(&callArgs, "p%d.(%s)", i, goTy)
		}
	}
	call := fmt.Sprintf("%s(%s)", compName, callArgs.String())

	switch rk {
	case "maybe":
		fmt.Fprintf(g.buf, "\tval := %s\n", call)
		g.buf.WriteString("\tif val == nil { return Rex_Maybe_Nothing{} }\n")
		g.buf.WriteString("\treturn Rex_Maybe_Just{F0: *val}\n")

	case "unit":
		fmt.Fprintf(g.buf, "\terr := %s\n", call)
		g.buf.WriteString("\tif err != nil { return Rex_Result_Err{F0: err.Error()} }\n")
		g.buf.WriteString("\treturn Rex_Result_Ok{F0: nil}\n")

	case "result":
		fmt.Fprintf(g.buf, "\tval, err := %s\n", call)
		g.buf.WriteString("\tif err != nil { return Rex_Result_Err{F0: err.Error()} }\n")
		g.buf.WriteString("\treturn Rex_Result_Ok{F0: val}\n")

	default:
		fmt.Fprintf(g.buf, "\treturn %s\n", call)
	}

	g.buf.WriteString("}\n\n")
}
