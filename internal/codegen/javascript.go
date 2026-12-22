// Package codegen — JavaScript backend.
//
// EmitJS converts an IR program into a JavaScript source file. The output is a
// standalone Node.js script that can be run with `node`.
package codegen

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/ir"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// EmitJS converts an IR program to JavaScript source code (browser target).
func EmitJS(prog *ir.Program, companions []JSCompanion, moduleMode string) (string, error) {
	return newJsGen(companions, moduleMode, false).emit(prog)
}

// EmitJSTests converts an IR program to an ES module that exports
// runTests(only), the browser-target counterpart of EmitGoTests.
func EmitJSTests(prog *ir.Program, companions []JSCompanion) (string, error) {
	return newJsGen(companions, "esm", true).emit(prog)
}

func newJsGen(companions []JSCompanion, moduleMode string, testMode bool) *jsGen {
	return &jsGen{
		buf:         &strings.Builder{},
		namer:       newNamer(),
		funcs:       map[*symbol.Symbol]*ir.Func{},
		ctors:       map[*symbol.Symbol]*jsCtorInfo{},
		types:       map[*symbol.Symbol]ir.DType{},
		positions:   map[*symbol.Symbol]string{},
		traits:      map[*symbol.Symbol]ir.DTrait{},
		never:       map[*symbol.Symbol]string{},
		impls:       map[*ir.Impl]string{},
		returnsUnit: map[*symbol.Symbol]bool{},
		companions:  companions,
		moduleMode:  moduleMode,
		testMode:    testMode,
	}
}

type jsCtorInfo struct {
	name   string
	fields []string // of a record, or nil
}

// ---------------------------------------------------------------------------
// Externals that this file implements itself
// ---------------------------------------------------------------------------

// jsBuiltins holds the functions of the runtime below for what exists without an import.
var jsBuiltins = map[*symbol.Symbol]string{
	symbol.ShowInt:   "$showInt",
	symbol.ShowFloat: "$showFloat",
	symbol.Not:       "$not",
	symbol.Error:     "$error",
	symbol.Todo:      "$todo",
}

// jsStdlib holds those for externals of the standard library, by module and name. One that
// is "" stands for returning the argument.
var jsStdlib = map[string]map[string]string{
	"IO":     {"write": "$write", "writeLine": "$writeLine"},
	"Result": {"try": "$try"},
	"Process": {
		"spawn": "$spawn", "send": "$send", "receive": "$receive", "receiveTimeout": "$receiveTimeout",
		"call": "$call", "tryCall": "$tryCall", "monitor": "$monitor",
	},
	"Js": {
		"jsGlobal": "$jsGlobal", "jsGet": "$jsGet", "jsSet": "$jsSet", "jsCall": "$jsCall",
		"jsNew": "$jsNew", "jsCallback": "$jsCallback", "jsNull": "null",
		"jsFromString": "", "jsFromInt": "$jsFromInt", "jsFromFloat": "", "jsFromBool": "",
		"jsToString": "$jsToString", "jsToInt": "$jsToInt", "jsToFloat": "$jsToFloat", "jsToBool": "$jsToBool",
	},
}

// jsFunctionFor returns the function of the runtime that stands for a symbol, if there is
// one.
func jsFunctionFor(s *symbol.Symbol) (string, bool) {
	name, ok := jsBuiltins[s]
	if s.Kind == symbol.External && s.Module.Package == symbol.StdPackage {
		name, ok = jsStdlib[s.Module.Path][s.Name]
	}
	return name, ok
}

// IsInJSRuntime reports whether a program for a browser needs no companion file for an external, because the runtime of this
// backend has it.
func IsInJSRuntime(s *symbol.Symbol) bool {
	_, ok := jsFunctionFor(s)
	return ok
}

// ---------------------------------------------------------------------------
// Generator state
// ---------------------------------------------------------------------------

type jsGen struct {
	buf    *strings.Builder
	indent int

	*namer
	funcs  map[*symbol.Symbol]*ir.Func    // at top level
	ctors  map[*symbol.Symbol]*jsCtorInfo // also those of records
	shared []*symbol.Symbol               // constructors without arguments that the program uses, see sharedValue
	types  map[*symbol.Symbol]ir.DType
	// The objects with the numbers of constructors, see positionsOf, and the types that have one
	positions map[*symbol.Symbol]string
	counted   []*symbol.Symbol
	traits    map[*symbol.Symbol]ir.DTrait
	never     map[*symbol.Symbol]string // by the trait: the dictionary for a type without values
	impls     map[*ir.Impl]string       // the class of the dictionaries of an impl
	// Functions in companion files with the result (). They can return anything, such as null
	returnsUnit map[*symbol.Symbol]bool
	loops       []*loop // those of the function that is being emitted which are around this place
	labels      int     // how many there are
	waits       bool    // the function that is being emitted may wait for a message, so it is a generator

	usesActors   bool        // of Std:Process
	hasCallbacks bool        // of Std:Js
	late         []ir.DConst // the constants from the first one on that may wait
	companions   []JSCompanion
	imports      []companionImport // one for each companion
	calls        string            // makes functions of companion files ones that say when they run, see $calls
	moduleMode   string            // module compilation mode

	// test mode support
	testMode  bool
	testFuncs []testFuncInfo
}

// companionImport says which functions of a companion file are used, and what
// they are called in the program.
type companionImport struct {
	functions, names []string
}

// ---------------------------------------------------------------------------
// Output helpers
// ---------------------------------------------------------------------------

func (g *jsGen) w(format string, args ...any) {
	for i := 0; i < g.indent; i++ {
		g.buf.WriteString("  ")
	}
	fmt.Fprintf(g.buf, format, args...)
	g.buf.WriteByte('\n')
}

// ---------------------------------------------------------------------------
// Main emit
// ---------------------------------------------------------------------------

func (g *jsGen) emit(prog *ir.Program) (string, error) {
	// Phase 1: analyze
	g.analyze(prog)
	g.useCompanions(prog)

	// Phase 2: emit module body
	body := &strings.Builder{}
	g.buf = &strings.Builder{}
	for _, d := range prog.Decls {
		switch d := d.(type) {
		case ir.DTrait:
			if g.never[d.Sym] != "" {
				g.emitNever(d)
			}
		case ir.DImpl:
			g.emitImpl(d.Impl)
		case ir.DFuncs:
			g.emitFuncs(&d.FuncGroup)
		case ir.DDict:
			g.w("const %s = %s;\n", g.names[d.Sym], g.newDict(d.DictDef))
		case ir.DConst:
			g.emitConst(d)
		case ir.DTest:
			if g.testMode && d.Skip == "" {
				g.emitDTest(d)
			}
		}
	}
	g.emitLateConstants()
	start := ""
	if g.testMode {
		g.emitTestRunner()
	} else {
		start = g.start(*prog.Start)
	}

	code := g.buf.String()
	// What does not come from the program, but has names like its definitions
	others := g.calls
	if g.hasCallbacks || slices.ContainsFunc(g.companions, func(c JSCompanion) bool { return c.Module.Package != symbol.StdPackage }) {
		others = "$listen();\n" + others
	}
	body.WriteString(runtimeFor(others + code + start))
	body.WriteString(others)
	for _, s := range g.shared { // before everything that can use them when the program starts
		fmt.Fprintf(body, "const %s = %s;\n", g.names[s], g.ctors[s].value(nil))
	}
	for _, s := range g.counted {
		numbers := make([]string, len(g.types[s].Ctors))
		for i, c := range g.types[s].Ctors {
			numbers[i] = fmt.Sprintf("%s: %d", c.Sym.Name, i)
		}
		fmt.Fprintf(body, "const %s = {%s};\n", g.positions[s], strings.Join(numbers, ", "))
	}
	fmt.Fprintf(body, "\n%s", code)

	// Phase 3: wrap in module format
	return g.wrapModule(body.String(), start)
}

// start returns the expression that runs the program.
func (g *jsGen) start(main ir.Callee) string {
	call := g.callStr(main, []string{"null"}) // a browser has no arguments
	isAlone := g.moduleMode != "cjs"          // then somebody else calls main
	if !g.usesActors {
		return fmt.Sprintf("$program(() => %s, %t)", call, isAlone)
	}
	if main.Waits {
		call = "yield " + call
	}
	late := ""
	if len(g.late) > 0 {
		late = "yield $constants(); "
	}
	return fmt.Sprintf("$actorProgram(function* () { %sreturn %s; }, %t)", late, call, isAlone)
}

// wrapModule wraps the emitted JS body in the appropriate module format. start is
// the expression that runs the program.
func (g *jsGen) wrapModule(body, start string) (string, error) {
	switch mode := g.moduleMode; mode {
	case "esm":
		var b strings.Builder
		for i, imp := range g.imports {
			fmt.Fprintf(&b, "import { %s } from %s;\n", imp.list(" as "), jsString("./"+g.companions[i].Filename))
		}
		if len(g.imports) > 0 {
			b.WriteString("\n")
		}
		b.WriteString(body)
		if !g.testMode {
			fmt.Fprintf(&b, "\nexport function main() { return %s; }\nmain();\n", start)
		}
		return b.String(), nil

	case "cjs": // who calls main gets the exit code, and nothing ends the process
		companions, err := g.inlineCompanions()
		return fmt.Sprintf("\"use strict\";\n\n%s%s\nmodule.exports = { main: () => %s };\n", companions, body, start), err

	default:
		// global or global:Name — IIFE mode
		name := "Rex"
		if rest, ok := strings.CutPrefix(mode, "global:"); ok {
			name = rest
		}
		companions, err := g.inlineCompanions()
		return fmt.Sprintf("const %s = (() => {\n\"use strict\";\n\n%s%s\nconst main = () => %s;\nmain();\nreturn { main };\n})();\n",
			name, companions, body, start), err
	}
}

// CheckModule reports what is wrong with a kind of module, which is what somebody wrote after --module=.
func CheckModule(kind string) error {
	name, named := strings.CutPrefix(kind, "global:")
	switch {
	case kind == "esm" || kind == "cjs" || kind == "global":
		return nil
	case !named:
		return fmt.Errorf("unknown kind of module '%s'. Use --module=esm (the default), --module=cjs, --module=global or --module=global:Name", kind)
	case !jsVariable.MatchString(name) || jsReserved[name] || slices.Contains(jsFixed, name):
		return fmt.Errorf("'%s' cannot be the name of a variable in JavaScript, and --module=global:Name makes one. Use a name with letters and digits, such as --module=global:App", name)
	}
	return nil
}

var jsVariable = regexp.MustCompile(`^[\p{L}_$][\p{L}\p{Nd}_$]*$`)

// jsFixed has the names that a script cannot declare, because every page has them for good.
var jsFixed = []string{"Infinity", "NaN", "undefined"}

// list returns what is between the braces of an import.
func (imp companionImport) list(as string) string {
	parts := make([]string, len(imp.functions))
	for i, f := range imp.functions {
		parts[i] = f + as + imp.names[i]
	}
	return strings.Join(parts, ", ")
}

// ---------------------------------------------------------------------------
// Phase 1: Analyze
// ---------------------------------------------------------------------------

func (g *jsGen) analyze(prog *ir.Program) {
	for _, d := range prog.Decls {
		switch d := d.(type) {
		case ir.DConst:
			if d.Sym.Name != "_" {
				g.global(d.Sym, jsDefinitionName(d.Sym))
			}

		case ir.DFuncs:
			for _, f := range d.Funcs {
				if f.Impl != nil {
					g.global(f.Sym, "$impl_"+implName(f.Impl.Decl.Trait, f.Impl.Decl.Target, f.Method))
				} else {
					g.global(f.Sym, jsDefinitionName(f.Sym))
				}
				g.funcs[f.Sym] = f
			}

		case ir.DType:
			g.types[d.Sym] = d
			if d.Record != nil {
				g.ctors[d.Record] = &jsCtorInfo{name: d.Record.Name, fields: d.Fields}
			}
			for _, c := range d.Ctors {
				g.ctors[c.Sym] = &jsCtorInfo{name: c.Sym.Name}
			}

		case ir.DTrait:
			g.traits[d.Sym] = d

		case ir.DImpl:
			g.impls[d.Impl] = g.unique(fmt.Sprintf("$dict_%s_%s", identifier(d.Decl.Trait.Name), identifier(d.Decl.Target.String())))

		case ir.DDict:
			g.global(d.Sym, "$dict_"+identifier(d.Sym.Name)+"_of")
			if d.Type == symbol.Never {
				g.never[d.Trait] = g.unique("$dict_" + identifier(d.Trait.Name) + "_of_nothing")
			}

		case ir.DExternal:
			if !IsInJSRuntime(d.Sym) {
				g.global(d.Sym, jsDefinitionName(d.Sym))
				g.returnsUnit[d.Sym] = isType(resultOf(d.Scheme.Ty), symbol.Unit)
			} else if d.Sym.Module.IsStd("Process") {
				g.usesActors = true
			} else if d.Sym.IsStd("Js", "jsCallback") {
				g.hasCallbacks = true
			}

		case ir.DTest:
			if g.testMode {
				test := testFuncInfo{name: d.Name, skip: d.Skip}
				if d.Skip == "" {
					test.funcName = fmt.Sprintf("$test_%d", len(g.testFuncs))
				}
				g.testFuncs = append(g.testFuncs, test)
			}
		}
	}
}

// useCompanions makes the functions of companion files available under the names
// of the externals. Like those of the program, they take all their arguments at once.
func (g *jsGen) useCompanions(prog *ir.Program) {
	for _, c := range g.companions {
		var imp companionImport
		for _, d := range prog.Decls {
			ext, ok := d.(ir.DExternal)
			if !ok || ext.Sym.Module != c.Module || IsInJSRuntime(ext.Sym) {
				continue
			}
			name := g.names[ext.Sym]
			if g.hasCallbacks && c.Module.Package != symbol.StdPackage && arityOf(ext.Scheme.Ty) > 0 {
				name = g.unique("$host_" + name)
				g.calls += fmt.Sprintf("const %s = $calls(%s);\n", g.names[ext.Sym], name)
			}
			imp.functions = append(imp.functions, ext.Sym.Name)
			imp.names = append(imp.names, name)
		}
		g.imports = append(g.imports, imp)
	}
}

// resultOf returns what a function of a type returns once it has all arguments.
func resultOf(ty types.Type) types.Type {
	for _, result, ok := types.SplitFun(ty); ok; _, result, ok = types.SplitFun(ty) {
		ty = result
	}
	return ty
}

// arityOf returns how many arguments a function of a type takes.
func arityOf(ty types.Type) int {
	for n := 0; ; n++ {
		_, result, ok := types.SplitFun(ty)
		if !ok {
			return n
		}
		ty = result
	}
}

// EmitBrowserHTML generates a minimal HTML wrapper for a browser JS app.
func EmitBrowserHTML(jsFileName string) string {
	return fmt.Sprintf(`<!DOCTYPE html>
<html>
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Rex App</title>
</head>
<body>
  <div id="app"></div>
  <script type="module" src="%s"></script>
</body>
</html>
`, jsFileName)
}
