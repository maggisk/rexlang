// Package codegen — Go backend.
//
// EmitGo converts an IR program into a Go source file. The output is a
// standalone main package that can be compiled with `go build`.
package codegen

import (
	"fmt"
	"slices"
	"strings"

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

// goTypeForExternalParam maps a Rex type to the Go type used in companion function parameters.
func goTypeForExternalParam(ty types.Type) string {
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

// GoSignature returns the first lines of the Go function that implements an
// external, or the variable if it is no function.
func GoSignature(d ir.DExternal) string {
	fi := analyzeGoExternal(d)
	result := goTypeForExternalParam(fi.retType)
	inside := func(i int) string { return goTypeForExternalParam(fi.retType.(types.TCon).Args[i]) }
	switch returnKind(fi.retType) {
	case "maybe":
		result = "*" + inside(0)
	case "unit":
		result = "error"
	case "result":
		result = "(" + inside(0) + ", error)"
	}
	if fi.arity == 0 {
		return fmt.Sprintf("var %s %s", CompanionName(d.Sym), goTypeForExternalParam(fi.retType))
	}
	params := make([]string, fi.arity)
	for i, p := range fi.params {
		params[i] = fmt.Sprintf("a%d %s", i+1, goTypeForExternalParam(p.ty))
	}
	return fmt.Sprintf("func %s(%s) %s {\n}", CompanionName(d.Sym), strings.Join(params, ", "), result)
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
		funcs:     map[*symbol.Symbol]*goFuncInfo{},
		typeNames: map[*symbol.Symbol]goTypeNames{},
		ctors:     map[*symbol.Symbol]*goCtorInfo{},
		records:   map[*symbol.Symbol]*goRecordInfo{},
		dispatch:  map[*symbol.Symbol]*goDispatcher{},
		impls:     map[goImplKey]*goImplCase{},
		testMode:  testMode,
	}
}

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

type goFuncInfo struct {
	arity   int
	params  []goParamInfo
	retType types.Type // of an external
	body    ir.Expr
}

type goParamInfo struct {
	sym *symbol.Symbol // nil for an external
	ty  types.Type
}

// goCtorInfo describes a constructor of a type that is not a record.
type goCtorInfo struct {
	goName string // of the struct
	arity  int
}

type goRecordInfo struct {
	goName string
	fields []string // as in Rex
}

// goDispatcher finds the impl of a trait method for a value.
type goDispatcher struct {
	goName string
	trait  *symbol.Symbol
	method *symbol.Symbol
	cases  []*goImplCase
}

type goImplKey struct {
	method *symbol.Symbol
	target types.Target
}

// goImplCase is a method of an impl.
type goImplCase struct {
	target types.Target
	goName string
	arity  int // how many lambdas its body starts with
}

// ---------------------------------------------------------------------------
// Generator state
// ---------------------------------------------------------------------------

type goGen struct {
	buf         *strings.Builder
	indent      int
	tempCounter int

	*namer
	funcs     map[*symbol.Symbol]*goFuncInfo
	typeNames map[*symbol.Symbol]goTypeNames   // of types with constructors and records
	ctors     map[*symbol.Symbol]*goCtorInfo   // but not those of records
	records   map[*symbol.Symbol]*goRecordInfo // by the type
	dispatch  map[*symbol.Symbol]*goDispatcher // by the method
	impls     map[goImplKey]*goImplCase
	// The same in the order of the program, because a map has none
	dispatchers []*goDispatcher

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

func (g *goGen) w(format string, args ...any) {
	for i := 0; i < g.indent; i++ {
		g.buf.WriteByte('\t')
	}
	fmt.Fprintf(g.buf, format, args...)
	g.buf.WriteByte('\n')
}

func (g *goGen) wn(format string, args ...any) {
	// write without newline
	for i := 0; i < g.indent; i++ {
		g.buf.WriteByte('\t')
	}
	fmt.Fprintf(g.buf, format, args...)
}

// ---------------------------------------------------------------------------
// Main emit
// ---------------------------------------------------------------------------

func (g *goGen) emit(prog *ir.Program) (string, error) {
	if err := checkPublicTypes(prog, "Go"); err != nil {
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
	} else if g.testMode {
		out.WriteString("import \"fmt\"\n\n")
	} else {
		out.WriteString("import (\n\t\"fmt\"\n\t\"os\"\n)\n\n")
	}

	// Emit type definitions (ADTs, records, tuples)
	out.WriteString(emitGoTypes(Types(prog), func(t ir.DType) goTypeNames { return g.typeNames[t.Sym] }))
	out.WriteString(g.emitTypeNames(Types(prog)))

	// Emit trait dispatch functions
	out.WriteString(g.emitTraitDispatchers())

	// Emit top-level functions
	g.buf = out
	for _, d := range prog.Decls {
		if err := g.emitDecl(d); err != nil {
			return "", err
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
		fmt.Fprintf(out, "\tos.Exit(int(%s(nil).(int64)))\n", g.names[prog.Main])
		out.WriteString("}\n")
	}

	return out.String(), nil
}

func (g *goGen) emitTestMain(out *strings.Builder) {
	out.WriteString("\nfunc main() {\n")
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
	for _, t := range Types(prog) {
		if t.Public {
			names := publicGoNames(t)
			g.typeNames[t.Sym] = names
			g.taken[names.name] = true
			for _, name := range names.ctors {
				g.taken[name] = true
			}
		}
	}
	for _, t := range Types(prog) {
		if !t.Public {
			g.typeNames[t.Sym] = g.privateGoNames(t)
		}
	}
	for _, d := range prog.Decls {
		switch d := d.(type) {
		case ir.DLet:
			if d.Sym.Name != "_" {
				g.global(d.Sym, goDefinitionName(d.Sym))
			}
			g.funcs[d.Sym] = analyzeGoFunc(d.Body)

		case ir.DLetRec:
			for _, b := range d.Bindings {
				g.global(b.Sym, goDefinitionName(b.Sym))
				g.funcs[b.Sym] = analyzeGoFunc(ir.EComplex{C: b.Bind})
			}

		case ir.DType:
			names := g.typeNames[d.Sym]
			if d.Record != nil {
				g.records[d.Sym] = &goRecordInfo{goName: names.name, fields: d.Fields}
			}
			for i, c := range d.Ctors {
				g.ctors[c.Sym] = &goCtorInfo{goName: names.ctors[i], arity: c.Args}
			}

		case ir.DImpl:
			for _, m := range d.Methods {
				impl := &goImplCase{
					target: d.Target,
					goName: g.unique(implName(d.Trait, d.Target, m.Sym)),
					arity:  len(analyzeGoFunc(m.Body).params),
				}
				g.impls[goImplKey{m.Sym, d.Target}] = impl
				dispatcher := g.dispatch[m.Sym]
				if dispatcher == nil {
					dispatcher = &goDispatcher{
						goName: g.unique("dispatch_" + identifier(d.Trait.Name) + "_" + identifier(m.Sym.Name)),
						trait:  d.Trait,
						method: m.Sym,
					}
					g.dispatch[m.Sym] = dispatcher
					g.dispatchers = append(g.dispatchers, dispatcher)
				}
				dispatcher.cases = append(dispatcher.cases, impl)
			}

		case ir.DExternal:
			g.global(d.Sym, goDefinitionName(d.Sym))
			g.funcs[d.Sym] = analyzeGoExternal(d)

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

// analyzeGoFunc splits a definition into its parameters and its body.
func analyzeGoFunc(body ir.Expr) *goFuncInfo {
	fi := &goFuncInfo{}
	for {
		e, ok := body.(ir.EComplex)
		if !ok {
			break
		}
		lam, ok := e.C.(ir.CLambda)
		if !ok {
			break
		}
		fi.params = append(fi.params, goParamInfo{sym: lam.Param})
		fi.arity++
		body = lam.Body
	}
	fi.body = body
	return fi
}

func analyzeGoExternal(d ir.DExternal) *goFuncInfo {
	fi := &goFuncInfo{retType: d.Ty}
	for {
		param, result, ok := types.SplitFun(fi.retType)
		if !ok {
			return fi
		}
		fi.params = append(fi.params, goParamInfo{ty: param})
		fi.arity++
		fi.retType = result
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
func emitGoTypes(types []ir.DType, nameOf func(ir.DType) goTypeNames) string {
	var b strings.Builder
	for _, t := range types {
		if t.Record != nil {
			continue
		}
		names := nameOf(t)
		iface := names.name
		fmt.Fprintf(&b, "type %s interface{ tag%s() int }\n\n", iface, iface)
		for tag, ctor := range t.Ctors {
			structName := names.ctors[tag]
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
		fmt.Fprintf(&b, "type %s struct {\n", nameOf(t).name)
		for _, field := range t.Fields {
			fmt.Fprintf(&b, "\t%s any\n", goFieldName(field))
		}
		b.WriteString("}\n\n")
	}
	return b.String()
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
// Trait dispatch
// ---------------------------------------------------------------------------

func (g *goGen) emitTraitDispatchers() string {
	var b strings.Builder
	for _, d := range g.dispatchers {
		fmt.Fprintf(&b, "func %s(args ...any) any {\n", d.goName)
		// Support curried calls for multi-arg methods (e.g., eq, compare)
		if d.cases[0].arity > 1 {
			b.WriteString("\tif len(args) == 1 {\n")
			fmt.Fprintf(&b, "\t\treturn func(b any) any { return %s(args[0], b) }\n", d.goName)
			b.WriteString("\t}\n")
		}
		b.WriteString("\tv := args[0]\n")
		// Handle nil (Unit) before the type switch
		for _, c := range d.cases {
			if c.target.Type == symbol.Unit {
				fmt.Fprintf(&b, "\tif v == nil { return %s(args...) }\n", c.goName)
			}
		}
		b.WriteString("\tswitch v.(type) {\n")
		for _, c := range d.cases {
			if c.target.Type != symbol.Unit { // already handled above
				fmt.Fprintf(&b, "\tcase %s:\n", g.goTypeForDispatch(c.target))
				fmt.Fprintf(&b, "\t\treturn %s(args...)\n", c.goName)
			}
		}
		b.WriteString("\tdefault:\n")
		fmt.Fprintf(&b, "\t\tpanic(\"no %s.%s instance\")\n", d.trait.Name, d.method.Name)
		b.WriteString("\t}\n")
		b.WriteString("}\n\n")
	}
	return b.String()
}

func (g *goGen) goTypeForDispatch(target types.Target) string {
	switch target.Type {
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
	case symbol.Tuple:
		return target.String()
	}
	return g.typeNames[target.Type].name
}

// ---------------------------------------------------------------------------
// Emit declarations
// ---------------------------------------------------------------------------

func (g *goGen) emitDecl(d ir.Decl) error {
	switch d := d.(type) {
	case ir.DLet:
		return g.emitDLet(d)
	case ir.DLetRec:
		for _, b := range d.Bindings {
			if err := g.emitDefinition(b.Sym); err != nil {
				return err
			}
		}
	case ir.DImpl:
		return g.emitDImpl(d)
	case ir.DExternal:
		return g.emitDExternal(d.Sym)
	case ir.DTest:
		if g.testMode {
			return g.emitDTest(d)
		}
	}
	return nil
}

func (g *goGen) emitDLet(d ir.DLet) error {
	// _ bindings: side-effect-only, always emit
	if d.Sym.Name == "_" {
		g.buf.WriteString("var _ = ")
		g.startFunction()
		if err := g.emitExprInline(d.Body); err != nil {
			return err
		}
		g.buf.WriteString("\n\n")
		return nil
	}
	return g.emitDefinition(d.Sym)
}

func (g *goGen) emitDefinition(sym *symbol.Symbol) error {
	fi := g.funcs[sym]
	g.startFunction()
	if fi.arity == 0 {
		// Top-level value (not a function) — emit as var any to keep polymorphic
		fmt.Fprintf(g.buf, "var %s any = ", g.names[sym])
		if err := g.emitExprInline(fi.body); err != nil {
			return err
		}
		g.buf.WriteString("\n\n")
		return nil
	}

	fmt.Fprintf(g.buf, "func %s(", g.names[sym])
	for i, p := range fi.params {
		if i > 0 {
			g.buf.WriteString(", ")
		}
		fmt.Fprintf(g.buf, "%s any", g.local(p.sym))
	}
	g.buf.WriteString(") any {\n")
	g.indent = 1
	if err := g.emitExprStmt(fi.body, true); err != nil {
		return err
	}
	g.buf.WriteString("}\n\n")
	g.indent = 0
	return nil
}

func (g *goGen) emitDExternal(sym *symbol.Symbol) error {
	fi := g.funcs[sym]
	goName := g.names[sym]
	compName := CompanionName(sym)

	if fi.arity == 0 {
		// Zero-arity: variable
		fmt.Fprintf(g.buf, "var %s any = %s\n\n", goName, compName)
		return nil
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
		goTy := goTypeForExternalParam(p.ty)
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
	return nil
}

func (g *goGen) emitDTest(d ir.DTest) error {
	// Find the test info from analyze phase
	for _, ti := range g.testFuncs {
		if ti.name == d.Name {
			fmt.Fprintf(g.buf, "func %s() {\n", ti.funcName)
			g.indent = 1
			g.startFunction()
			if err := g.emitExprStmt(d.Body, false); err != nil {
				return err
			}
			g.buf.WriteString("}\n\n")
			g.indent = 0
			return nil
		}
	}
	return nil
}

func (g *goGen) emitDImpl(d ir.DImpl) error {
	for _, m := range d.Methods {
		fi := analyzeGoFunc(m.Body)
		fmt.Fprintf(g.buf, "func %s(args ...any) any {\n", g.impls[goImplKey{m.Sym, d.Target}].goName)
		g.indent = 1
		g.startFunction()
		for i, p := range fi.params {
			if p.sym.Name == "_" {
				g.w("_ = args[%d]", i)
			} else {
				g.w("%s := args[%d]", g.local(p.sym), i)
			}
		}
		if err := g.emitExprStmt(fi.body, true); err != nil {
			return err
		}
		g.buf.WriteString("}\n\n")
		g.indent = 0
	}
	return nil
}

// ---------------------------------------------------------------------------
// Emit expressions
// ---------------------------------------------------------------------------

// emitExprStmt emits an expression as a statement. If isReturn is true,
// the result is returned.
func (g *goGen) emitExprStmt(expr ir.Expr, isReturn bool) error {
	switch e := expr.(type) {
	case ir.EAtom:
		if isReturn {
			g.wn("return ")
			g.emitAtom(e.A)
			g.buf.WriteByte('\n')
		} else if _, isUnit := e.A.(ir.AUnit); !isUnit {
			// Skip bare unit in non-return position (bare `nil` is invalid Go)
			g.wn("_ = ")
			g.emitAtom(e.A)
			g.buf.WriteByte('\n')
		}
		return nil

	case ir.EComplex:
		return g.emitCExprStmt(e.C, isReturn)

	case ir.ELet:
		// CAssert bindings: emit as statement (no variable needed)
		if _, isAssert := e.Bind.(ir.CAssert); isAssert {
			if err := g.emitCExprStmt(e.Bind, false); err != nil {
				return err
			}
			return g.emitExprStmt(e.Body, isReturn)
		}
		varName := g.local(e.Sym)
		// Use explicit any type to avoid Go type issues when value is used polymorphically
		g.wn("var %s any = ", varName)
		if err := g.emitCExprInline(e.Bind); err != nil {
			return err
		}
		g.buf.WriteByte('\n')
		return g.emitExprStmt(e.Body, isReturn)

	case ir.ELetRec:
		// Declare variables first, then assign (for mutual recursion)
		for _, b := range e.Bindings {
			g.w("var %s any", g.local(b.Sym))
		}
		for _, b := range e.Bindings {
			g.wn("%s = ", g.local(b.Sym))
			if err := g.emitCExprInline(b.Bind); err != nil {
				return err
			}
			g.buf.WriteByte('\n')
		}
		return g.emitExprStmt(e.Body, isReturn)
	}
	return fmt.Errorf("unknown expr type: %T", expr)
}

// emitExprInline emits an expression as an inline value (for var initializers etc).
func (g *goGen) emitExprInline(expr ir.Expr) error {
	switch e := expr.(type) {
	case ir.EAtom:
		g.emitAtom(e.A)
		return nil
	case ir.EComplex:
		return g.emitCExprInline(e.C)
	default:
		// Complex expressions that need statements: wrap in IIFE
		g.buf.WriteString("func() any {\n")
		g.indent++
		if err := g.emitExprStmt(expr, true); err != nil {
			return err
		}
		g.indent--
		for i := 0; i < g.indent; i++ {
			g.buf.WriteByte('\t')
		}
		g.buf.WriteString("}()")
		return nil
	}
}

// emitCExprStmt emits a complex expression as a statement.
func (g *goGen) emitCExprStmt(c ir.CExpr, isReturn bool) error {
	switch c := c.(type) {
	case ir.CIf:
		g.w("if %s {", g.atomToBool(c.Cond))
		g.indent++
		if err := g.emitExprStmt(c.Then, isReturn); err != nil {
			return err
		}
		g.indent--
		g.w("} else {")
		g.indent++
		if err := g.emitExprStmt(c.Else, isReturn); err != nil {
			return err
		}
		g.indent--
		g.w("}")
		return nil

	case ir.CMatch:
		return g.emitMatch(c, isReturn)

	case ir.CAssert:
		g.wn("if !(any(")
		g.emitAtom(c.Expr)
		fmt.Fprintf(g.buf, ").(bool)) { panic(\"assert failed at line %d\") }\n", c.Line)
		return nil

	default:
		if isReturn {
			g.wn("return ")
		} else { // Go rejects most values that nothing uses
			g.wn("var _ any = ")
		}
		if err := g.emitCExprInline(c); err != nil {
			return err
		}
		g.buf.WriteByte('\n')
		return nil
	}
}

// emitCExprInline emits a complex expression as an inline value.
func (g *goGen) emitCExprInline(c ir.CExpr) error {
	switch c := c.(type) {
	case ir.CAtom:
		g.emitAtom(c.A)
		return nil

	case ir.CApp:
		return g.emitApp(c)

	case ir.CBinop:
		return g.emitBinop(c)

	case ir.CUnaryMinus:
		switch c.Expr.(type) {
		case ir.AInt, ir.AFloat:
			g.buf.WriteString("(-")
			g.emitAtom(c.Expr)
			g.buf.WriteString(")")
		default:
			g.buf.WriteString("rexNegate(")
			g.emitAtom(c.Expr)
			g.buf.WriteString(")")
		}
		return nil

	case ir.CIf:
		// Inline if → Go ternary via IIFE
		g.buf.WriteString("func() any {\n")
		g.indent++
		g.w("if %s {", g.atomToBool(c.Cond))
		g.indent++
		if err := g.emitExprStmt(c.Then, true); err != nil {
			return err
		}
		g.indent--
		g.w("} else {")
		g.indent++
		if err := g.emitExprStmt(c.Else, true); err != nil {
			return err
		}
		g.indent--
		g.w("}")
		g.indent--
		for i := 0; i < g.indent; i++ {
			g.buf.WriteByte('\t')
		}
		g.buf.WriteString("}()")
		return nil

	case ir.CMatch:
		// Inline match → IIFE
		g.buf.WriteString("func() any {\n")
		g.indent++
		if err := g.emitMatch(c, true); err != nil {
			return err
		}
		g.indent--
		for i := 0; i < g.indent; i++ {
			g.buf.WriteByte('\t')
		}
		g.buf.WriteString("}()")
		return nil

	case ir.CLambda:
		return g.emitLambda(c)

	case ir.CRecord:
		return g.emitRecord(c)

	case ir.CFieldAccess:
		return g.emitFieldAccess(c)

	case ir.CRecordUpdate:
		return g.emitRecordUpdate(c)

	case ir.CList:
		return g.emitList(c)

	case ir.CTuple:
		return g.emitTuple(c)

	case ir.CStringInterp:
		return g.emitStringInterp(c)

	case ir.CAssert:
		// As inline expression, wrap in IIFE
		g.buf.WriteString("func() any { if !(any(")
		g.emitAtom(c.Expr)
		fmt.Fprintf(g.buf, ").(bool)) { panic(\"assert failed at line %d\") }; return nil }()", c.Line)
		return nil
	}
	return fmt.Errorf("unknown cexpr type: %T", c)
}

// ---------------------------------------------------------------------------
// Application
// ---------------------------------------------------------------------------

func (g *goGen) emitApp(c ir.CApp) error {
	// Static impl method call (Type:member arg) — direct call, no dispatch
	if ref, ok := c.Func.(ir.AImplRef); ok {
		impl := g.impls[goImplKey{ref.Method, ref.Target}]
		switch {
		case impl.arity == 1:
			fmt.Fprintf(g.buf, "%s(", impl.goName)
			g.emitAtom(c.Arg)
			g.buf.WriteString(")")
		case impl.arity > 1:
			g.emitPartialApp(impl.goName, impl.arity, c.Arg)
		default:
			// Value-bodied member that evaluates to a function
			fmt.Fprintf(g.buf, "rex__apply(%s(), ", impl.goName)
			g.emitAtom(c.Arg)
			g.buf.WriteString(")")
		}
		return nil
	}

	if v, ok := c.Func.(ir.AVar); ok {
		if name := goBuiltins[v.Sym]; name != "" {
			fmt.Fprintf(g.buf, "%s(", name)
			g.emitAtom(c.Arg)
			g.buf.WriteString(")")
			return nil
		}
		if d := g.dispatch[v.Sym]; d != nil {
			fmt.Fprintf(g.buf, "%s(", d.goName)
			g.emitAtom(c.Arg)
			g.buf.WriteString(")")
			return nil
		}
		// Known top-level function: direct call or partial application
		if fi := g.funcs[v.Sym]; fi != nil && fi.arity == 1 {
			fmt.Fprintf(g.buf, "%s(", g.names[v.Sym])
			g.emitAtom(c.Arg)
			g.buf.WriteString(")")
			return nil
		} else if fi != nil && fi.arity > 1 {
			// Return a closure that collects the remaining arguments
			g.emitPartialApp(g.names[v.Sym], fi.arity, c.Arg)
			return nil
		}
	}

	// Unknown / variable function: use rex__apply
	g.buf.WriteString("rex__apply(")
	g.emitAtom(c.Func)
	g.buf.WriteString(", ")
	g.emitAtom(c.Arg)
	g.buf.WriteString(")")
	return nil
}

// goBuiltins are the functions of the runtime for what exists without an import.
var goBuiltins = map[*symbol.Symbol]string{
	symbol.ShowInt:   "rex_showInt",
	symbol.ShowFloat: "rex_showFloat",
	symbol.Not:       "rex_not",
	symbol.Error:     "rex_error",
	symbol.Todo:      "rex_todo",
}

// emitPartialApp emits a closure that captures the first arg and waits for remaining args.
// For a 2-arg function f, emitPartialApp("f", 2, arg) emits:
//
//	func(a1 any) any { return f(arg, a1) }
//
// For a 3-arg function, it nests further.
func (g *goGen) emitPartialApp(goName string, arity int, firstArg ir.Atom) {
	remaining := arity - 1
	// Build nested closures from outside in
	var params []string
	for i := 0; i < remaining; i++ {
		param := fmt.Sprintf("_pa%d", i)
		params = append(params, param)
		fmt.Fprintf(g.buf, "func(%s any) any { return ", param)
	}
	// Innermost: call the function with all args
	fmt.Fprintf(g.buf, "%s(", goName)
	g.emitAtom(firstArg)
	for _, p := range params {
		fmt.Fprintf(g.buf, ", %s", p)
	}
	g.buf.WriteString(")")
	// Close all the nested functions
	for range params {
		g.buf.WriteString(" }")
	}
}

// ---------------------------------------------------------------------------
// Binary operators
// ---------------------------------------------------------------------------

func (g *goGen) emitBinop(c ir.CBinop) error {
	switch c.Op {
	case "Add":
		return g.emitArithBinop(c, "+")
	case "Sub":
		return g.emitArithBinop(c, "-")
	case "Mul":
		return g.emitArithBinop(c, "*")
	case "Div":
		// Avoid compile-time constant division by zero — use runtime variable
		if isLiteralZero(c.Right) {
			g.buf.WriteString("func() int64 { d := int64(0); return ")
			g.emitAtomAsInt(c.Left)
			g.buf.WriteString(" / d }()")
			return nil
		}
		return g.emitArithBinop(c, "/")
	case "Mod":
		// Avoid compile-time constant modulo by zero — use explicit panic with distinct message
		if isLiteralZero(c.Right) {
			g.buf.WriteString("func() int64 { panic(\"runtime error: modulo by zero\") }()")
			return nil
		}
		g.buf.WriteString("(")
		g.emitAtomAsInt(c.Left)
		g.buf.WriteString(" % ")
		g.emitAtomAsInt(c.Right)
		g.buf.WriteString(")")
		return nil
	case "Eq":
		g.buf.WriteString("rex_eq(")
		g.emitAtom(c.Left)
		g.buf.WriteString(", ")
		g.emitAtom(c.Right)
		g.buf.WriteString(")")
		return nil
	case "Neq":
		g.buf.WriteString("!rex_eq(")
		g.emitAtom(c.Left)
		g.buf.WriteString(", ")
		g.emitAtom(c.Right)
		g.buf.WriteString(")")
		return nil
	case "Lt":
		g.buf.WriteString("(rex_compare(")
		g.emitAtom(c.Left)
		g.buf.WriteString(", ")
		g.emitAtom(c.Right)
		g.buf.WriteString(") < 0)")
		return nil
	case "Gt":
		g.buf.WriteString("(rex_compare(")
		g.emitAtom(c.Left)
		g.buf.WriteString(", ")
		g.emitAtom(c.Right)
		g.buf.WriteString(") > 0)")
		return nil
	case "Leq":
		g.buf.WriteString("(rex_compare(")
		g.emitAtom(c.Left)
		g.buf.WriteString(", ")
		g.emitAtom(c.Right)
		g.buf.WriteString(") <= 0)")
		return nil
	case "Geq":
		g.buf.WriteString("(rex_compare(")
		g.emitAtom(c.Left)
		g.buf.WriteString(", ")
		g.emitAtom(c.Right)
		g.buf.WriteString(") >= 0)")
		return nil
	case "And":
		g.buf.WriteString("(")
		g.emitAtomAsBool(c.Left)
		g.buf.WriteString(" && ")
		g.emitAtomAsBool(c.Right)
		g.buf.WriteString(")")
		return nil
	case "Or":
		g.buf.WriteString("(")
		g.emitAtomAsBool(c.Left)
		g.buf.WriteString(" || ")
		g.emitAtomAsBool(c.Right)
		g.buf.WriteString(")")
		return nil
	case "Concat":
		g.buf.WriteString("(")
		g.emitAtomAsString(c.Left)
		g.buf.WriteString(" + ")
		g.emitAtomAsString(c.Right)
		g.buf.WriteString(")")
		return nil
	case "Cons":
		g.buf.WriteString("&RexList{Head: ")
		g.emitAtom(c.Left)
		g.buf.WriteString(", Tail: ")
		g.emitAtomAsList(c.Right)
		g.buf.WriteString("}")
		return nil
	}
	return fmt.Errorf("unknown binop: %s", c.Op)
}

func (g *goGen) emitArithBinop(c ir.CBinop, op string) error {
	isFloat := isType(c.Ty, symbol.Float) || isFloatAtom(c.Left) || isFloatAtom(c.Right)
	isInt := isType(c.Ty, symbol.Int) || isIntAtom(c.Left) || isIntAtom(c.Right)
	if isFloat {
		g.buf.WriteString("(")
		g.emitAtomAsFloat(c.Left)
		fmt.Fprintf(g.buf, " %s ", op)
		g.emitAtomAsFloat(c.Right)
		g.buf.WriteString(")")
	} else if isInt {
		g.buf.WriteString("(")
		g.emitAtomAsInt(c.Left)
		fmt.Fprintf(g.buf, " %s ", op)
		g.emitAtomAsInt(c.Right)
		g.buf.WriteString(")")
	} else {
		// Unknown type — use runtime dispatch
		fmt.Fprintf(g.buf, "rex_arith(")
		g.emitAtom(c.Left)
		fmt.Fprintf(g.buf, ", ")
		g.emitAtom(c.Right)
		fmt.Fprintf(g.buf, ", %q)", op)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Lambda / closure
// ---------------------------------------------------------------------------

func (g *goGen) emitLambda(c ir.CLambda) error {
	fmt.Fprintf(g.buf, "func(%s any) any {\n", g.local(c.Param))
	g.indent++
	if err := g.emitExprStmt(c.Body, true); err != nil {
		return err
	}
	g.indent--
	for i := 0; i < g.indent; i++ {
		g.buf.WriteByte('\t')
	}
	g.buf.WriteString("}")
	return nil
}

// ---------------------------------------------------------------------------
// Records
// ---------------------------------------------------------------------------

func (g *goGen) emitRecord(c ir.CRecord) error {
	fmt.Fprintf(g.buf, "%s{", g.records[c.Type].goName)
	for i, f := range c.Fields {
		if i > 0 {
			g.buf.WriteString(", ")
		}
		fmt.Fprintf(g.buf, "%s: ", goFieldName(f.Name))
		g.emitAtom(f.Value)
	}
	g.buf.WriteString("}")
	return nil
}

func (g *goGen) emitFieldAccess(c ir.CFieldAccess) error {
	g.emitAtom(c.Record)
	fmt.Fprintf(g.buf, ".(%s).%s", g.records[c.Type].goName, goFieldName(c.Field))
	return nil
}

func (g *goGen) emitRecordUpdate(c ir.CRecordUpdate) error {
	g.buf.WriteString("func() any {\n")
	g.indent++
	g.w("copy := any(%s).(%s)", g.atomStr(c.Record), g.records[c.Updates[0].Types[0]].goName)
	for _, u := range c.Updates {
		g.emitFieldUpdate("copy", u)
	}
	g.w("return copy")
	g.indent--
	for i := 0; i < g.indent; i++ {
		g.buf.WriteByte('\t')
	}
	g.buf.WriteString("}()")
	return nil
}

func (g *goGen) emitFieldUpdate(varName string, u ir.FieldUpdate) {
	// Nested path: clone each intermediate record
	last := len(u.Path) - 1
	outer, inners := make([]string, last), make([]string, last)
	for i, field := range u.Path[:last] {
		outer[i] = varName
		inners[i] = g.fresh()
		g.w("%s := %s.%s.(%s)", inners[i], varName, goFieldName(field), g.records[u.Types[i+1]].goName)
		varName = inners[i]
	}
	g.wn("%s.%s = ", varName, goFieldName(u.Path[last]))
	g.emitAtom(u.Value)
	g.buf.WriteByte('\n')
	// Write back up the chain
	for i := last - 1; i >= 0; i-- {
		g.w("%s.%s = %s", outer[i], goFieldName(u.Path[i]), inners[i])
	}
}

// ---------------------------------------------------------------------------
// Lists
// ---------------------------------------------------------------------------

func (g *goGen) emitList(c ir.CList) error {
	if len(c.Items) == 0 {
		g.buf.WriteString("(*RexList)(nil)")
		return nil
	}
	// Build cons list from right to left
	g.buf.WriteString("&RexList{Head: ")
	g.emitAtom(c.Items[0])
	for i := 1; i < len(c.Items); i++ {
		g.buf.WriteString(", Tail: &RexList{Head: ")
		g.emitAtom(c.Items[i])
	}
	// Close with nil tails
	g.buf.WriteString(", Tail: (*RexList)(nil)")
	for i := 1; i < len(c.Items); i++ {
		g.buf.WriteString("}")
	}
	g.buf.WriteString("}")
	return nil
}

// ---------------------------------------------------------------------------
// Tuples
// ---------------------------------------------------------------------------

func (g *goGen) emitTuple(c ir.CTuple) error {
	if len(c.Items) == 0 {
		g.buf.WriteString("nil") // unit
		return nil
	}
	fmt.Fprintf(g.buf, "Tuple%d{", len(c.Items))
	for i, item := range c.Items {
		if i > 0 {
			g.buf.WriteString(", ")
		}
		g.emitAtom(item)
	}
	g.buf.WriteString("}")
	return nil
}

// ---------------------------------------------------------------------------
// String interpolation
// ---------------------------------------------------------------------------

func (g *goGen) emitStringInterp(c ir.CStringInterp) error {
	if len(c.Parts) == 0 {
		g.buf.WriteString(`""`)
		return nil
	}
	if len(c.Parts) == 1 {
		g.buf.WriteString("rex_display(")
		g.emitAtom(c.Parts[0])
		g.buf.WriteString(")")
		return nil
	}
	// Use a builder pattern for multiple parts
	parts := make([]string, 0, len(c.Parts))
	for _, p := range c.Parts {
		if s, ok := p.(ir.AString); ok {
			parts = append(parts, fmt.Sprintf("%q", s.Value))
		} else {
			parts = append(parts, fmt.Sprintf("rex_display(%s)", g.atomStr(p)))
		}
	}
	g.buf.WriteString(strings.Join(parts, " + "))
	return nil
}

// ---------------------------------------------------------------------------
// Pattern matching
// ---------------------------------------------------------------------------

func (g *goGen) emitMatch(c ir.CMatch, isReturn bool) error {
	scrutVar := g.atomStr(c.Scrutinee)
	if v, ok := c.Scrutinee.(ir.AVar); ok && v.Sym.Kind == symbol.Constructor {
		scrutVar = "any(" + scrutVar + ")" // a struct
	}

	for i, arm := range c.Arms {
		cond, bindings := g.patternCondition(scrutVar, arm.Pat)

		if cond == "" || cond == "true" {
			// Unconditional (wildcard, variable)
			if i > 0 {
				g.w("} else {")
			}
			g.indent++
			for _, b := range bindings {
				g.w("var %s any = %s", g.local(b.sym), b.expr)
				g.w("_ = %s", g.local(b.sym))
			}
			if err := g.emitExprStmt(arm.Body, isReturn); err != nil {
				return err
			}
			g.indent--
			if i > 0 {
				g.w("}")
			}
			return nil
		}

		if i == 0 {
			g.w("if %s {", cond)
		} else {
			g.w("} else if %s {", cond)
		}
		g.indent++
		for _, b := range bindings {
			g.w("var %s any = %s", g.local(b.sym), b.expr)
			g.w("_ = %s", g.local(b.sym))
		}
		if err := g.emitExprStmt(arm.Body, isReturn); err != nil {
			return err
		}
		g.indent--
	}

	if len(c.Arms) > 0 {
		g.w("} else {")
		g.indent++
		g.w(`panic("non-exhaustive match")`)
		g.indent--
		g.w("}")
	}
	return nil
}

type patBinding struct {
	sym  *symbol.Symbol
	expr string
}

func (g *goGen) patternCondition(scrutExpr string, pat ir.Pattern) (string, []patBinding) {
	switch p := pat.(type) {
	case ir.PWild:
		return "true", nil

	case ir.PVar:
		return "true", []patBinding{{sym: p.Sym, expr: scrutExpr}}

	case ir.PInt:
		return fmt.Sprintf("rex_eq(%s, int64(%d))", scrutExpr, p.Value), nil

	case ir.PFloat:
		return fmt.Sprintf("rex_eq(%s, float64(%g))", scrutExpr, p.Value), nil

	case ir.PString:
		return fmt.Sprintf("rex_eq(%s, %q)", scrutExpr, p.Value), nil

	case ir.PBool:
		if p.Value {
			return fmt.Sprintf("rex_eq(%s, true)", scrutExpr), nil
		}
		return fmt.Sprintf("rex_eq(%s, false)", scrutExpr), nil

	case ir.PUnit:
		return "true", nil

	case ir.PNil:
		return fmt.Sprintf("(%s.(*RexList) == nil || %s == nil)", scrutExpr, scrutExpr), nil

	case ir.PCons:
		return g.emitConsPattern(scrutExpr, p)

	case ir.PTuple:
		var conds []string
		var bindings []patBinding
		for i, subPat := range p.Pats {
			fieldExpr := fmt.Sprintf("%s.(Tuple%d).F%d", scrutExpr, len(p.Pats), i)
			c, b := g.patternCondition(fieldExpr, subPat)
			if c != "" && c != "true" {
				conds = append(conds, c)
			}
			bindings = append(bindings, b...)
		}
		cond := "true"
		if len(conds) > 0 {
			cond = strings.Join(conds, " && ")
		}
		return cond, bindings

	case ir.PCtor:
		castExpr := fmt.Sprintf("%s.(%s)", scrutExpr, g.ctors[p.Sym].goName)

		var conds []string
		var bindings []patBinding
		conds = append(conds, fmt.Sprintf("func() bool { _, ok := %s; return ok }()", castExpr))

		for i, subPat := range p.Args {
			fieldExpr := fmt.Sprintf("%s.F%d", castExpr, i)
			c, b := g.patternCondition(fieldExpr, subPat)
			if c != "" && c != "true" {
				conds = append(conds, c)
			}
			bindings = append(bindings, b...)
		}

		return strings.Join(conds, " && "), bindings

	case ir.PRecord:
		structName := g.records[p.Type].goName
		var bindings []patBinding
		var conds []string
		for _, f := range p.Fields {
			fieldExpr := fmt.Sprintf("%s.(%s).%s", scrutExpr, structName, goFieldName(f.Name))
			c, b := g.patternCondition(fieldExpr, f.Pat)
			if c != "" && c != "true" {
				conds = append(conds, c)
			}
			bindings = append(bindings, b...)
		}
		cond := "true"
		if len(conds) > 0 {
			cond = strings.Join(conds, " && ")
		}
		return cond, bindings
	}
	return "true", nil
}

func (g *goGen) emitConsPattern(scrutExpr string, p ir.PCons) (string, []patBinding) {
	cond := fmt.Sprintf("func() bool { l, ok := %s.(*RexList); return ok && l != nil }()", scrutExpr)

	var bindings []patBinding

	// Get head and tail
	headExpr := fmt.Sprintf("(%s.(*RexList)).Head", scrutExpr)
	tailExpr := fmt.Sprintf("any((%s.(*RexList)).Tail)", scrutExpr)

	headCond, headBindings := g.patternCondition(headExpr, p.Head)
	tailCond, tailBindings := g.patternCondition(tailExpr, p.Tail)

	bindings = append(bindings, headBindings...)
	bindings = append(bindings, tailBindings...)

	var allConds []string
	allConds = append(allConds, cond)
	if headCond != "" && headCond != "true" {
		allConds = append(allConds, headCond)
	}
	if tailCond != "" && tailCond != "true" {
		allConds = append(allConds, tailCond)
	}

	return strings.Join(allConds, " && "), bindings
}

// ---------------------------------------------------------------------------
// Atoms
// ---------------------------------------------------------------------------

func (g *goGen) emitAtom(a ir.Atom) {
	g.buf.WriteString(g.atomStr(a))
}

func (g *goGen) atomStr(a ir.Atom) string {
	switch a := a.(type) {
	case ir.AInt:
		return fmt.Sprintf("int64(%d)", a.Value)
	case ir.AFloat:
		return fmt.Sprintf("float64(%g)", a.Value)
	case ir.AString:
		return fmt.Sprintf("%q", a.Value)
	case ir.ABool:
		if a.Value {
			return "true"
		}
		return "false"
	case ir.AUnit:
		return "nil"
	case ir.AImplRef:
		// Static impl method reference (Type:member) — no runtime dispatch.
		impl := g.impls[goImplKey{a.Method, a.Target}]
		if impl.arity == 0 {
			// Value-bodied member (e.g. decoder = ...) — evaluate it
			return impl.goName + "()"
		}
		return g.buildCurriedClosure(impl.goName, impl.arity)
	case ir.AVar:
		return g.varStr(a.Sym)
	}
	return "nil"
}

// varStr returns a variable, definition or constructor as a value.
func (g *goGen) varStr(sym *symbol.Symbol) string {
	if name := goBuiltins[sym]; name != "" {
		return fmt.Sprintf("func(v any) any { return %s(v) }", name)
	}
	switch sym.Kind {
	case symbol.Local:
		return g.local(sym)
	case symbol.Method:
		if d := g.dispatch[sym]; d != nil {
			return fmt.Sprintf("func(a any) any { return %s(a) }", d.goName)
		}
		// No type has an impl, so nothing can call it
		return fmt.Sprintf("func(a any) any { panic(\"no %s.%s instance\") }", sym.Owner.Name, sym.Name)
	case symbol.Constructor:
		if ri := g.records[sym.Owner]; ri != nil {
			return g.recordAsClosure(ri)
		}
		ci := g.ctors[sym]
		if ci.arity == 0 {
			return ci.goName + "{}"
		}
		return g.ctorAsClosure(ci)
	}
	if fi := g.funcs[sym]; fi != nil && fi.arity > 0 {
		return g.buildCurriedClosure(g.names[sym], fi.arity)
	}
	return g.names[sym]
}

func (g *goGen) ctorAsClosure(ci *goCtorInfo) string {
	fields := make([]string, ci.arity)
	for i := range fields {
		fields[i] = fmt.Sprintf("F%d", i)
	}
	return curriedStruct(ci.goName, fields)
}

func (g *goGen) recordAsClosure(ri *goRecordInfo) string {
	fields := make([]string, len(ri.fields))
	for i, f := range ri.fields {
		fields[i] = goFieldName(f)
	}
	return curriedStruct(ri.goName, fields)
}

// curriedStruct returns a function that takes the fields of a struct one by one.
func curriedStruct(goName string, fields []string) string {
	values := make([]string, len(fields))
	for i, f := range fields {
		values[i] = fmt.Sprintf("%s: a%d", f, i)
	}
	result := fmt.Sprintf("%s{%s}", goName, strings.Join(values, ", "))
	for i := len(fields) - 1; i >= 0; i-- {
		result = fmt.Sprintf("func(a%d any) any { return %s }", i, result)
	}
	return result
}

func (g *goGen) buildCurriedClosure(goName string, arity int) string {
	if arity == 1 {
		return fmt.Sprintf("func(a any) any { return %s(a) }", goName)
	}
	// Build nested closures
	var params []string
	for i := 0; i < arity; i++ {
		params = append(params, fmt.Sprintf("a%d", i))
	}

	// Innermost call
	callArgs := strings.Join(params, ", ")
	result := fmt.Sprintf("%s(%s)", goName, callArgs)

	// Wrap from inside out
	for i := arity - 1; i >= 0; i-- {
		result = fmt.Sprintf("func(%s any) any { return %s }", params[i], result)
	}
	return result
}

// ---------------------------------------------------------------------------
// Typed atom accessors
// ---------------------------------------------------------------------------

func (g *goGen) emitAtomAsInt(a ir.Atom) {
	if _, ok := a.(ir.AInt); ok {
		g.emitAtom(a)
		return
	}
	g.buf.WriteString(g.atomStr(a))
	g.buf.WriteString(".(int64)")
}

func (g *goGen) emitAtomAsFloat(a ir.Atom) {
	if _, ok := a.(ir.AFloat); ok {
		g.emitAtom(a)
		return
	}
	g.buf.WriteString(g.atomStr(a))
	g.buf.WriteString(".(float64)")
}

func (g *goGen) emitAtomAsBool(a ir.Atom) {
	if _, ok := a.(ir.ABool); ok {
		g.emitAtom(a)
		return
	}
	g.buf.WriteString(g.atomStr(a))
	g.buf.WriteString(".(bool)")
}

func (g *goGen) emitAtomAsString(a ir.Atom) {
	if _, ok := a.(ir.AString); ok {
		g.emitAtom(a)
		return
	}
	g.buf.WriteString(g.atomStr(a))
	g.buf.WriteString(".(string)")
}

func (g *goGen) emitAtomAsList(a ir.Atom) {
	s := g.atomStr(a)
	// If it's already a *RexList literal, don't cast
	if strings.HasPrefix(s, "&RexList") || strings.HasPrefix(s, "(*RexList)(nil)") {
		g.buf.WriteString(s)
		return
	}
	fmt.Fprintf(g.buf, "func() *RexList { if v, ok := %s.(*RexList); ok { return v }; return nil }()", s)
}

func (g *goGen) atomToBool(a ir.Atom) string {
	if b, ok := a.(ir.ABool); ok {
		if b.Value {
			return "true"
		}
		return "false"
	}
	return fmt.Sprintf("%s.(bool)", g.atomStr(a))
}

// ---------------------------------------------------------------------------
// Go type helpers
// ---------------------------------------------------------------------------

func isIntAtom(a ir.Atom) bool {
	switch v := a.(type) {
	case ir.AInt:
		return true
	case ir.AVar:
		return isType(v.Ty, symbol.Int)
	}
	return false
}

func isFloatAtom(a ir.Atom) bool {
	switch v := a.(type) {
	case ir.AFloat:
		return true
	case ir.AVar:
		return isType(v.Ty, symbol.Float)
	}
	return false
}

func isLiteralZero(a ir.Atom) bool {
	v, ok := a.(ir.AInt)
	return ok && v.Value == 0
}
