// Package codegen — JavaScript backend.
//
// EmitJS converts an IR program into a JavaScript source file. The output is a
// standalone Node.js script that can be run with `node`.
package codegen

import (
	"fmt"
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/ir"
	"github.com/maggisk/rexlang/internal/symbol"
	"github.com/maggisk/rexlang/internal/types"
)

// JSCompanion is a JavaScript file that implements the externals of a module.
type JSCompanion struct {
	Module   *symbol.Module
	Filename string // next to the compiled program
	Source   string
}

// JSCompanions returns the companion files that a program needs. sourceOf returns
// the text of the one that a module has, or "".
func JSCompanions(prog *ir.Program, sourceOf func(*symbol.Module) string) []JSCompanion {
	taken := map[string]bool{"main.mjs": true, "rex_prelude.mjs": true, "rex_tests.mjs": true}
	var companions []JSCompanion
	for _, d := range prog.Decls {
		ext, ok := d.(ir.DExternal)
		if !ok || jsFunctionFor(ext.Sym) != nil || slices.ContainsFunc(companions, func(c JSCompanion) bool { return c.Module == ext.Sym.Module }) {
			continue
		}
		m := ext.Sym.Module
		source := sourceOf(m)
		if source == "" {
			continue
		}
		// Files of two modules can have the same name. Some file systems do
		// not tell uppercase from lowercase.
		name := m.Path[strings.LastIndex(m.Path, ".")+1:]
		if taken[strings.ToLower(name)+".mjs"] {
			name = modulePath(m, ".", true)
		}
		taken[strings.ToLower(name)+".mjs"] = true
		companions = append(companions, JSCompanion{Module: m, Filename: name + ".mjs", Source: source})
	}
	return companions
}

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
		buf:        &strings.Builder{},
		namer:      newNamer(),
		funcs:      map[*symbol.Symbol]*jsFuncInfo{},
		ctors:      map[*symbol.Symbol]*jsCtorInfo{},
		typeTags:   map[*symbol.Symbol]string{},
		dispatch:   map[*symbol.Symbol]*jsDispatcher{},
		impls:      map[jsImplKey]*jsImplCase{},
		companions: companions,
		moduleMode: moduleMode,
		testMode:   testMode,
	}
}

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

type jsFuncInfo struct {
	arity  int
	params []*symbol.Symbol
	body   ir.Expr
}

type jsCtorInfo struct {
	name   string
	tag    string // the $type, as a string literal
	arity  int
	fields []string // of a record
}

// jsDispatcher finds the impl of a trait method for a value.
type jsDispatcher struct {
	jsName string
	cases  []*jsImplCase
}

type jsImplKey struct {
	method *symbol.Symbol
	target ir.Target
}

// jsImplCase is a method of an impl.
type jsImplCase struct {
	target ir.Target
	jsName string
	arity  int // how many lambdas its body starts with
}

// ---------------------------------------------------------------------------
// Externals that this file implements itself
// ---------------------------------------------------------------------------

// jsFunction is a function of the runtime below that stands for a builtin or an
// external of the standard library.
type jsFunction struct {
	jsName string // or "" if it returns its argument
	arity  int
}

var jsBuiltins = map[*symbol.Symbol]*jsFunction{
	symbol.ShowInt:   {"$showInt", 1},
	symbol.ShowFloat: {"$showFloat", 1},
	symbol.Not:       {"$not", 1},
	symbol.Error:     {"$error", 1},
	symbol.Todo:      {"$todo", 1},
}

// jsStdlib holds the functions for externals, by module and name.
var jsStdlib = map[string]map[string]*jsFunction{
	"IO":     {"println": {"$println", 1}, "print": {"$print", 1}},
	"String": {"toString": {"$display", 1}},
	"Process": {
		"spawn": {"$spawn", 1}, "send": {"$send", 2}, "receive": {"$receive", 1}, "call": {"$call", 2},
	},
	"Js": {
		"jsGlobal": {"$jsGlobal", 1}, "jsGet": {"$jsGet", 2}, "jsSet": {"$jsSet", 3}, "jsCall": {"$jsCall", 3},
		"jsNew": {"$jsNew", 2}, "jsCallback": {"$jsCallback", 1}, "jsNull": {"null", 0},
		"jsFromString": {"", 1}, "jsFromInt": {"", 1}, "jsFromFloat": {"", 1}, "jsFromBool": {"", 1},
		"jsToString": {"$jsToString", 1}, "jsToInt": {"$jsToInt", 1}, "jsToFloat": {"$jsToFloat", 1}, "jsToBool": {"$jsToBool", 1},
	},
}

// jsFunctionFor returns the function of the runtime that stands for a symbol, or
// nil.
func jsFunctionFor(s *symbol.Symbol) *jsFunction {
	if s.Kind == symbol.External && s.Module.Package == symbol.StdPackage {
		return jsStdlib[s.Module.Path][s.Name]
	}
	return jsBuiltins[s]
}

// ---------------------------------------------------------------------------
// Generator state
// ---------------------------------------------------------------------------

type jsGen struct {
	buf         *strings.Builder
	indent      int
	tempCounter int

	*namer
	funcs    map[*symbol.Symbol]*jsFuncInfo
	ctors    map[*symbol.Symbol]*jsCtorInfo // also those of records
	typeTags map[*symbol.Symbol]string      // the $type of each type
	dispatch map[*symbol.Symbol]*jsDispatcher
	impls    map[jsImplKey]*jsImplCase
	// The same in the order of the program, because maps have none
	dispatchers []*jsDispatcher

	usesConcurrency bool // of Std:Process
	usesJsFfi       bool // of Std:Js
	companions      []JSCompanion
	imports         []companionImport // one for each companion
	wrappers        []string          // definitions that call companion files
	moduleMode      string            // module compilation mode

	// test mode support
	testMode  bool
	testFuncs []testFuncInfo
}

// companionImport says which functions of a companion file are used, and what
// they are called in the program.
type companionImport struct {
	functions, names []string
}

func (g *jsGen) fresh() string {
	g.tempCounter++
	return fmt.Sprintf("_t%d", g.tempCounter)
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

func (g *jsGen) wn(format string, args ...any) {
	for i := 0; i < g.indent; i++ {
		g.buf.WriteString("  ")
	}
	fmt.Fprintf(g.buf, format, args...)
}

func (g *jsGen) raw(s string) {
	g.buf.WriteString(s)
	g.buf.WriteByte('\n')
}

// ---------------------------------------------------------------------------
// Main emit
// ---------------------------------------------------------------------------

func (g *jsGen) emit(prog *ir.Program) (string, error) {
	if err := checkPublicTypes(prog, "JavaScript"); err != nil {
		return "", err
	}
	// Phase 1: analyze
	g.analyze(prog)
	g.useCompanions(prog)

	// Phase 2: emit module body
	body := &strings.Builder{}
	body.WriteString(g.emitRuntimeHelpers())
	if g.testMode {
		body.WriteString(g.emitMissingExternals(prog))
	}
	g.buf = body
	for _, d := range prog.Decls {
		if err := g.emitDecl(d); err != nil {
			return "", err
		}
	}
	for _, d := range g.dispatchers {
		g.emitDispatcher(d)
	}
	start := ""
	if g.testMode {
		g.emitTestRunner()
	} else {
		start = g.names[prog.Main] + "(null)"
	}

	// Phase 3: wrap in module format
	return g.wrapModule(body.String(), start), nil
}

// wrapModule wraps the emitted JS body in the appropriate module format. start is
// the expression that runs the program.
func (g *jsGen) wrapModule(body, start string) string {
	if len(g.wrappers) > 0 {
		body = strings.Join(g.wrappers, "\n") + "\n\n" + body
	}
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
		return b.String()

	case "cjs":
		return fmt.Sprintf("\"use strict\";\n\n%s%s\nmodule.exports = { main: () => %s };\n", g.inlineCompanions(), body, start)

	default:
		// global or global:Name — IIFE mode
		name := "Rex"
		if rest, ok := strings.CutPrefix(mode, "global:"); ok {
			name = rest
		}
		return fmt.Sprintf("const %s = (() => {\n\"use strict\";\n\n%s%s\nreturn { main: () => %s };\n})();\n%s.main();\n",
			name, g.inlineCompanions(), body, start, name)
	}
}

// list returns what is between the braces of an import.
func (imp companionImport) list(as string) string {
	parts := make([]string, len(imp.functions))
	for i, f := range imp.functions {
		parts[i] = f + as + imp.names[i]
	}
	return strings.Join(parts, ", ")
}

// inlineCompanions returns the companion files as part of the program. Each has
// a scope of its own, so that their names cannot clash.
func (g *jsGen) inlineCompanions() string {
	var b strings.Builder
	for i, imp := range g.imports {
		source := strings.ReplaceAll(g.companions[i].Source, "export function ", "function ")
		source = strings.ReplaceAll(source, "export const ", "const ")
		fmt.Fprintf(&b, "const { %s } = (() => {\n%s\nreturn { %s };\n})();\n\n", imp.list(": "), source, strings.Join(imp.functions, ", "))
	}
	return b.String()
}

// ---------------------------------------------------------------------------
// Phase 1: Analyze
// ---------------------------------------------------------------------------

func (g *jsGen) analyze(prog *ir.Program) {
	for _, d := range prog.Decls {
		switch d := d.(type) {
		case ir.DLet:
			if d.Sym.Name != "_" {
				g.global(d.Sym, jsDefinitionName(d.Sym))
			}
			g.funcs[d.Sym] = analyzeJSFunc(d.Body)

		case ir.DLetRec:
			for _, b := range d.Bindings {
				g.global(b.Sym, jsDefinitionName(b.Sym))
				g.funcs[b.Sym] = analyzeJSFunc(ir.EComplex{C: b.Bind})
			}

		case ir.DType:
			tag := jsString(jsTypeTag(d))
			g.typeTags[d.Sym] = tag
			if d.Record != nil {
				g.ctors[d.Record] = &jsCtorInfo{name: d.Record.Name, tag: tag, arity: len(d.Fields), fields: d.Fields}
			}
			for _, c := range d.Ctors {
				g.ctors[c.Sym] = &jsCtorInfo{name: c.Sym.Name, tag: tag, arity: c.Args}
			}

		case ir.DImpl:
			for _, m := range d.Methods {
				impl := &jsImplCase{
					target: d.Target,
					jsName: g.unique("$" + implName(d.Trait, d.Target, m.Sym)),
					arity:  analyzeJSFunc(m.Body).arity,
				}
				g.impls[jsImplKey{m.Sym, d.Target}] = impl
				dispatcher := g.dispatch[m.Sym]
				if dispatcher == nil {
					dispatcher = &jsDispatcher{jsName: g.unique("$dispatch_" + identifier(d.Trait.Name) + "_" + identifier(m.Sym.Name))}
					g.dispatch[m.Sym] = dispatcher
					g.dispatchers = append(g.dispatchers, dispatcher)
				}
				dispatcher.cases = append(dispatcher.cases, impl)
			}

		case ir.DExternal:
			if jsFunctionFor(d.Sym) == nil {
				g.global(d.Sym, jsDefinitionName(d.Sym))
			} else if d.Sym.Module.IsStd("Process") {
				g.usesConcurrency = true
			} else if d.Sym.Module.IsStd("Js") {
				g.usesJsFfi = true
			}

		case ir.DTest:
			if g.testMode {
				g.testFuncs = append(g.testFuncs, testFuncInfo{
					name:     d.Name,
					funcName: fmt.Sprintf("$test_%d", len(g.testFuncs)),
				})
			}
		}
	}
}

// useCompanions makes the functions of companion files available under the names
// of the externals. Those functions take all their arguments at once.
func (g *jsGen) useCompanions(prog *ir.Program) {
	for _, c := range g.companions {
		var imp companionImport
		for _, d := range prog.Decls {
			ext, ok := d.(ir.DExternal)
			if !ok || ext.Sym.Module != c.Module || jsFunctionFor(ext.Sym) != nil {
				continue
			}
			name := g.names[ext.Sym]
			host := "$" + name
			imp.functions = append(imp.functions, ext.Sym.Name)
			imp.names = append(imp.names, host)
			g.wrappers = append(g.wrappers, fmt.Sprintf("const %s = %s;", name, curried(host, arityOf(ext.Ty))))
		}
		g.imports = append(g.imports, imp)
	}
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

// curried returns a function that takes the arguments of another one by one.
func curried(jsName string, arity int) string {
	if arity <= 1 {
		return jsName
	}
	params := make([]string, arity)
	for i := range params {
		params[i] = fmt.Sprintf("a%d", i)
	}
	result := fmt.Sprintf("%s(%s)", jsName, strings.Join(params, ", "))
	for _, p := range slices.Backward(params) {
		result = fmt.Sprintf("((%s) => %s)", p, result)
	}
	return result
}

// analyzeJSFunc splits a definition into its parameters and its body.
func analyzeJSFunc(body ir.Expr) *jsFuncInfo {
	f := analyzeGoFunc(body)
	fi := &jsFuncInfo{arity: f.arity, body: f.body}
	for _, p := range f.params {
		fi.params = append(fi.params, p.sym)
	}
	return fi
}

// ---------------------------------------------------------------------------
// Runtime helpers
// ---------------------------------------------------------------------------

func (g *jsGen) emitRuntimeHelpers() string {
	var b strings.Builder

	// $eq: structural equality
	b.WriteString(`function $eq(a, b) {
  if (a === b) return true;
  if (a === null || b === null) return a === b;
  if (typeof a !== typeof b) return false;
  if (typeof a === "object") {
    if (a.$tag !== undefined && b.$tag !== undefined) {
      if (a.$tag !== b.$tag) return false;
      const ka = Object.keys(a), kb = Object.keys(b);
      if (ka.length !== kb.length) return false;
      for (const k of ka) { if (k !== "$tag" && !$eq(a[k], b[k])) return false; }
      return true;
    }
    if (Array.isArray(a) && Array.isArray(b)) {
      if (a.length !== b.length) return false;
      for (let i = 0; i < a.length; i++) { if (!$eq(a[i], b[i])) return false; }
      return true;
    }
    const ka = Object.keys(a), kb = Object.keys(b);
    if (ka.length !== kb.length) return false;
    for (const k of ka) { if (!$eq(a[k], b[k])) return false; }
    return true;
  }
  return false;
}

`)

	// $compare: structural comparison
	b.WriteString(`function $compare(a, b) {
  if (typeof a === "number" && typeof b === "number") return a < b ? -1 : a > b ? 1 : 0;
  if (typeof a === "string" && typeof b === "string") return a < b ? -1 : a > b ? 1 : 0;
  if (typeof a === "boolean" && typeof b === "boolean") return (a ? 1 : 0) - (b ? 1 : 0);
  return 0;
}

`)

	// $display: convert any value to string
	b.WriteString(`function $display(v) {
  if (v === null) return "()";
  if (typeof v === "number") return Number.isInteger(v) ? String(v) : String(v);
  if (typeof v === "string") return v;
  if (typeof v === "boolean") return v ? "true" : "false";
  if (Array.isArray(v)) return "(" + v.map($display).join(", ") + ")";
  if (typeof v === "object") {
    if (v.$tag === "Cons") {
      const items = [];
      let cur = v;
      while (cur !== null && cur.$tag === "Cons") { items.push($display(cur.head)); cur = cur.tail; }
      return "[" + items.join(", ") + "]";
    }
    if (v.$tag === "Nil") return "[]";
    if (v.$tag !== undefined) {
      const fields = Object.keys(v).filter(k => k !== "$tag" && k !== "$type");
      if (fields.length === 0) return v.$tag;
      return v.$tag + " " + fields.map(k => $display(v[k])).join(" ");
    }
    const entries = Object.entries(v);
    return "{ " + entries.map(([k, val]) => k + " = " + $display(val)).join(", ") + " }";
  }
  return String(v);
}

`)

	// $$apply: apply a function to an argument
	b.WriteString(`function $$apply(f, arg) {
  return f(arg);
}

`)

	// Builtins
	b.WriteString(`function $println(v) { console.log($display(v)); return null; }
function $print(v) { console.log($display(v)); return null; }`)
	b.WriteString(`
function $showInt(v) { return String(v); }
function $showFloat(v) { return String(v); }
function $not(v) { return !v; }
`)
	errorMsg := `typeof msg === "string" ? msg : $display(msg)`
	if g.testMode {
		errorMsg = `"error: " + msg` // what a failing native test prints
	}
	fmt.Fprintf(&b, `function $error(msg) { throw new Error(%s); }
function $todo(msg) { throw new Error("TODO: " + (typeof msg === "string" ? msg : $display(msg))); }

`, errorMsg)

	// Concurrency runtime — synchronous CPS actors
	if g.usesConcurrency {
		// An actor is run by whoever sends to it, so a wait outside an actor can
		// never end, and a read from an empty mailbox yields undefined. Neither
		// may let a test pass, so test mode turns both into errors.
		mailbox, testWait := "[]", ""
		if g.testMode {
			mailbox, testWait = "new $TestMailbox()", " || _currentPid.id === 0"
			b.WriteString(`class $TestMailbox extends Array {
  shift() {
    if (this.length === 0) throw new Error("waited for a message that never came (on the browser target, receive can only wait when it is the whole value of a let)");
    return super.shift();
  }
}
`)
		}
		fmt.Fprintf(&b, `// Actor runtime — direct function calls via CPS-transformed receive().
// spawn(f) runs f, which sets pid._resume = (msg) => { ... } and returns.
// send(pid, msg) calls pid._resume(msg) synchronously.
// call(pid, msgFn) sends and reads the reply from a buffer.
let _pidCounter = 0;
let _currentPid = { ch: %[1]s, id: 0, _resume: null };

function $spawn(f) {
  const pid = { ch: %[1]s, id: ++_pidCounter, _resume: null };
  const prevPid = _currentPid;
  _currentPid = pid;
  f(pid);
  _currentPid = prevPid;
  return pid;
}

function $send(pid, msg) {
  if (pid._resume) {
    const resume = pid._resume;
    pid._resume = null;
    const prevPid = _currentPid;
    _currentPid = pid;
    resume(msg);
    _currentPid = prevPid;
  } else {
    pid.ch.push(msg);
  }
  return null;
}

function $receive(pid) { return pid.ch.shift(); }

function $receive_cps(pid, handler) {
  if (pid.ch.length > 0%[2]s) {
    handler(pid.ch.shift());
  } else {
    pid._resume = handler;
  }
}

function $call(targetPid, msgFn) {
  const replyPid = { ch: %[1]s, id: ++_pidCounter, _resume: null };
  const msg = msgFn(replyPid);
  if (targetPid._resume) {
    const resume = targetPid._resume;
    targetPid._resume = null;
    const prevPid = _currentPid;
    _currentPid = targetPid;
    resume(msg);
    _currentPid = prevPid;
  } else {
    targetPid.ch.push(msg);
  }
  return replyPid.ch.shift();
}

function $getSelf() { return _currentPid; }

`, mailbox, testWait)
	}

	// Js FFI runtime helpers
	if g.usesJsFfi {
		b.WriteString(`// Std:Js FFI helpers
function $listToArray(lst) {
  const arr = [];
  while (lst !== null && lst.$tag === "Cons") { arr.push(lst.head); lst = lst.tail; }
  return arr;
}
function $jsOk(v) { return {$tag: "Ok", $type: "Result", _0: v}; }
function $jsErr(msg) { return {$tag: "Err", $type: "Result", _0: msg}; }
function $jsGlobal(name) {
  try { const v = globalThis[name]; if (v === undefined) return $jsErr("global not found: " + name); return $jsOk(v); }
  catch(e) { return $jsErr(e.message); }
}
function $jsGet(prop, obj) {
  try { return $jsOk(obj[prop]); }
  catch(e) { return $jsErr(e.message); }
}
function $jsSet(prop, obj, val) {
  try { obj[prop] = val; return $jsOk(null); }
  catch(e) { return $jsErr(e.message); }
}
function $jsCall(method, args, obj) {
  try { return $jsOk(obj[method](...$listToArray(args))); }
  catch(e) { return $jsErr(e.message); }
}
function $jsNew(name, args) {
  try { const C = globalThis[name]; if (!C) return $jsErr("constructor not found: " + name); return $jsOk(new C(...$listToArray(args))); }
  catch(e) { return $jsErr(e.message); }
}
function $jsCallback(f) {
  return (function() { return f(arguments[0] !== undefined ? arguments[0] : null); });
}
function $jsToString(v) {
  if (typeof v === "string") return $jsOk(v);
  return $jsErr("expected string, got " + typeof v);
}
function $jsToInt(v) {
  if (typeof v === "number" && Number.isInteger(v)) return $jsOk(v);
  return $jsErr("expected integer, got " + typeof v);
}
function $jsToFloat(v) {
  if (typeof v === "number") return $jsOk(v);
  return $jsErr("expected number, got " + typeof v);
}
function $jsToBool(v) {
  if (typeof v === "boolean") return $jsOk(v);
  return $jsErr("expected boolean, got " + typeof v);
}

`)
	}

	return b.String()
}

// ---------------------------------------------------------------------------
// Declarations
// ---------------------------------------------------------------------------

func (g *jsGen) emitDecl(d ir.Decl) error {
	switch d := d.(type) {
	case ir.DLet:
		return g.emitDLet(d)
	case ir.DLetRec:
		for _, b := range d.Bindings {
			if err := g.emitFunction(g.names[b.Sym], g.funcs[b.Sym]); err != nil {
				return err
			}
		}
	case ir.DImpl:
		for _, m := range d.Methods {
			if err := g.emitFunction(g.impls[jsImplKey{m.Sym, d.Target}].jsName, analyzeJSFunc(m.Body)); err != nil {
				return err
			}
		}
	case ir.DTest:
		if g.testMode {
			return g.emitDTest(d)
		}
	}
	return nil
}

func (g *jsGen) emitDLet(d ir.DLet) error {
	// _ bindings: side-effect-only, always emit as IIFE
	if d.Sym.Name == "_" {
		g.wn("(() => {\n")
		g.indent++
		g.startFunction()
		if err := g.emitExprStmt(d.Body, true); err != nil {
			return err
		}
		g.indent--
		g.w("})();\n")
		return nil
	}
	fi := g.funcs[d.Sym]
	if fi.arity > 0 {
		return g.emitFunction(g.names[d.Sym], fi)
	}
	// Top-level value (not a function) — emit as const
	g.wn("const %s = ", g.names[d.Sym])
	g.startFunction()
	if err := g.emitExprInline(fi.body); err != nil {
		return err
	}
	g.buf.WriteString(";\n\n")
	return nil
}

func (g *jsGen) emitFunction(jsName string, fi *jsFuncInfo) error {
	g.startFunction()
	params := make([]string, len(fi.params))
	for i, p := range fi.params {
		params[i] = g.local(p)
		if params[i] == "_" { // two parameters cannot have one name
			params[i] = fmt.Sprintf("_%d", i)
		}
	}
	g.w("function %s(%s) {", jsName, strings.Join(params, ", "))
	g.indent = 1
	if err := g.emitExprStmt(fi.body, true); err != nil {
		return err
	}
	g.indent = 0
	g.buf.WriteString("}\n\n")
	return nil
}

// ---------------------------------------------------------------------------
// Trait dispatch
// ---------------------------------------------------------------------------

// emitDispatcher emits a function that calls the impl for its first argument.
func (g *jsGen) emitDispatcher(d *jsDispatcher) {
	g.w("function %s(x) {", d.jsName)
	g.indent = 1
	for _, c := range d.cases {
		condition := ""
		switch c.target.Type {
		case symbol.Int:
			condition = `typeof x === "number" && Number.isInteger(x)`
		case symbol.Float:
			condition = `typeof x === "number" && !Number.isInteger(x)`
		case symbol.String:
			condition = `typeof x === "string"`
		case symbol.Bool:
			condition = `typeof x === "boolean"`
		case symbol.List: // an empty one looks like ()
			condition = `x === null || typeof x === "object" && x.$tag === "Cons"`
		case symbol.Unit:
			condition = `x === null`
		case symbol.Tuple:
			condition = fmt.Sprintf("Array.isArray(x) && x.length === %d", c.target.Size)
		default:
			// ADT or record — check $type field
			condition = fmt.Sprintf(`typeof x === "object" && x !== null && x.$type === %s`, g.typeTags[c.target.Type])
		}
		g.w("if (%s) return %s(x);", condition, c.jsName)
	}
	g.w(`throw new Error("No trait instance for: " + $display(x));`)
	g.indent = 0
	g.buf.WriteString("}\n\n")
}

// ---------------------------------------------------------------------------
// Emit expressions
// ---------------------------------------------------------------------------

func (g *jsGen) emitExprStmt(expr ir.Expr, isReturn bool) error {
	switch e := expr.(type) {
	case ir.EAtom:
		if isReturn {
			g.wn("return ")
			g.emitAtom(e.A)
			g.buf.WriteString(";\n")
		} else {
			g.wn("")
			g.emitAtom(e.A)
			g.buf.WriteString(";\n")
		}
		return nil

	case ir.EComplex:
		return g.emitCExprStmt(e.C, isReturn)

	case ir.ELet:
		// CPS transform for receive(pid): instead of blocking, set _resume callback
		if g.usesConcurrency && isReceiveCall(e.Bind) {
			varName := g.local(e.Sym)
			// Extract the pid argument from receive(pid)
			app := e.Bind.(ir.CApp)
			pidArg := g.atomStr(app.Arg)
			g.w("$receive_cps(%s, (%s) => {", pidArg, varName)
			g.indent++
			if err := g.emitExprStmt(e.Body, true); err != nil {
				return err
			}
			g.indent--
			g.w("});")
			return nil
		}

		if _, isAssert := e.Bind.(ir.CAssert); isAssert {
			if err := g.emitCExprStmt(e.Bind, false); err != nil {
				return err
			}
			return g.emitExprStmt(e.Body, isReturn)
		}

		if e.Sym.Name == "_" {
			g.wn("")
		} else {
			g.wn("const %s = ", g.local(e.Sym))
		}
		if err := g.emitCExprInline(e.Bind); err != nil {
			return err
		}
		g.buf.WriteString(";\n")
		return g.emitExprStmt(e.Body, isReturn)

	case ir.ELetRec:
		// Declare variables first, then assign (for mutual recursion)
		for _, b := range e.Bindings {
			g.w("let %s;", g.local(b.Sym))
		}
		for _, b := range e.Bindings {
			g.wn("%s = ", g.local(b.Sym))
			if err := g.emitCExprInline(b.Bind); err != nil {
				return err
			}
			g.buf.WriteString(";\n")
		}
		return g.emitExprStmt(e.Body, isReturn)
	}
	return fmt.Errorf("unknown expr type: %T", expr)
}

func (g *jsGen) emitExprInline(expr ir.Expr) error {
	switch e := expr.(type) {
	case ir.EAtom:
		g.emitAtom(e.A)
		return nil
	case ir.EComplex:
		return g.emitCExprInline(e.C)
	default:
		// Complex expressions that need statements: wrap in IIFE
		g.buf.WriteString("(() => {\n")
		g.indent++
		if err := g.emitExprStmt(expr, true); err != nil {
			return err
		}
		g.indent--
		for i := 0; i < g.indent; i++ {
			g.buf.WriteString("  ")
		}
		g.buf.WriteString("})()")
		return nil
	}
}

func (g *jsGen) emitCExprStmt(c ir.CExpr, isReturn bool) error {
	switch c := c.(type) {
	case ir.CIf:
		g.w("if (%s) {", g.atomStr(c.Cond))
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
		g.w("%s", g.assertStmt(c))
		if isReturn {
			g.w("return null;")
		}
		return nil

	default:
		if isReturn {
			g.wn("return ")
		} else {
			g.wn("")
		}
		if err := g.emitCExprInline(c); err != nil {
			return err
		}
		g.buf.WriteString(";\n")
		return nil
	}
}

// assertStmt fails on anything but true, so a defect that yields undefined
// cannot pass for a successful assertion.
func (g *jsGen) assertStmt(c ir.CAssert) string {
	return fmt.Sprintf(`if (%s !== true) throw new Error("assert failed at line %d");`, g.atomStr(c.Expr), c.Line)
}

func (g *jsGen) emitCExprInline(c ir.CExpr) error {
	switch c := c.(type) {
	case ir.CAtom:
		g.emitAtom(c.A)
		return nil

	case ir.CApp:
		return g.emitApp(c)

	case ir.CBinop:
		return g.emitBinop(c)

	case ir.CUnaryMinus:
		g.buf.WriteString("(-")
		g.emitAtom(c.Expr)
		g.buf.WriteString(")")
		return nil

	case ir.CIf:
		// Inline if → ternary
		g.buf.WriteString("(")
		g.emitAtom(c.Cond)
		g.buf.WriteString(" ? ")
		if err := g.emitExprInline(c.Then); err != nil {
			return err
		}
		g.buf.WriteString(" : ")
		if err := g.emitExprInline(c.Else); err != nil {
			return err
		}
		g.buf.WriteString(")")
		return nil

	case ir.CMatch:
		// Inline match → IIFE
		g.buf.WriteString("(() => {\n")
		g.indent++
		if err := g.emitMatch(c, true); err != nil {
			return err
		}
		g.indent--
		for i := 0; i < g.indent; i++ {
			g.buf.WriteString("  ")
		}
		g.buf.WriteString("})()")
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
		fmt.Fprintf(g.buf, "(() => { %s return null; })()", g.assertStmt(c))
		return nil
	}
	return fmt.Errorf("unknown cexpr type: %T", c)
}

// ---------------------------------------------------------------------------
// Application
// ---------------------------------------------------------------------------

func (g *jsGen) emitApp(c ir.CApp) error {
	switch fn := c.Func.(type) {
	case ir.AImplRef:
		// Static impl method call (Type:member arg) — direct call, no dispatch
		impl := g.impls[jsImplKey{fn.Method, fn.Target}]
		if impl.arity > 0 {
			g.emitCall(impl.jsName, impl.arity, c.Arg)
			return nil
		}
		// Value-bodied member that evaluates to a function
		fmt.Fprintf(g.buf, "$$apply(%s(), ", impl.jsName)
		g.emitAtom(c.Arg)
		g.buf.WriteString(")")
		return nil

	case ir.AVar:
		if f := jsFunctionFor(fn.Sym); f != nil && f.jsName == "" {
			g.emitAtom(c.Arg)
			return nil
		} else if f != nil && f.arity > 0 {
			g.emitCall(f.jsName, f.arity, c.Arg)
			return nil
		}
		if d := g.dispatch[fn.Sym]; d != nil {
			g.emitCall(d.jsName, 1, c.Arg)
			return nil
		}
		// Known top-level function: direct call or partial application
		if fi := g.funcs[fn.Sym]; fi != nil && fi.arity > 0 {
			g.emitCall(g.names[fn.Sym], fi.arity, c.Arg)
			return nil
		}
	}

	// Unknown / variable function: use $$apply
	g.buf.WriteString("$$apply(")
	g.emitAtom(c.Func)
	g.buf.WriteString(", ")
	g.emitAtom(c.Arg)
	g.buf.WriteString(")")
	return nil
}

// emitCall calls a function that takes all its arguments at once. If it takes
// more than one, the result is a function that collects the remaining ones.
func (g *jsGen) emitCall(jsName string, arity int, firstArg ir.Atom) {
	remaining := arity - 1
	var params []string
	for i := 0; i < remaining; i++ {
		param := fmt.Sprintf("_pa%d", i)
		params = append(params, param)
		fmt.Fprintf(g.buf, "((%s) => ", param)
	}
	fmt.Fprintf(g.buf, "%s(", jsName)
	g.emitAtom(firstArg)
	for _, p := range params {
		fmt.Fprintf(g.buf, ", %s", p)
	}
	g.buf.WriteString(")")
	for range params {
		g.buf.WriteString(")")
	}
}

// ---------------------------------------------------------------------------
// Binary operators
// ---------------------------------------------------------------------------

func (g *jsGen) emitBinop(c ir.CBinop) error {
	switch c.Op {
	case "Add":
		g.buf.WriteString("(")
		g.emitAtom(c.Left)
		g.buf.WriteString(" + ")
		g.emitAtom(c.Right)
		g.buf.WriteString(")")
		return nil
	case "Sub":
		g.buf.WriteString("(")
		g.emitAtom(c.Left)
		g.buf.WriteString(" - ")
		g.emitAtom(c.Right)
		g.buf.WriteString(")")
		return nil
	case "Mul":
		g.buf.WriteString("(")
		g.emitAtom(c.Left)
		g.buf.WriteString(" * ")
		g.emitAtom(c.Right)
		g.buf.WriteString(")")
		return nil
	case "Div":
		if isFloatType(c.Ty) || isFloatAtom(c.Left) || isFloatAtom(c.Right) {
			g.buf.WriteString("(")
			g.emitAtom(c.Left)
			g.buf.WriteString(" / ")
			g.emitAtom(c.Right)
			g.buf.WriteString(")")
		} else {
			// Integer division: Math.trunc
			g.buf.WriteString("Math.trunc(")
			g.emitAtom(c.Left)
			g.buf.WriteString(" / ")
			g.emitAtom(c.Right)
			g.buf.WriteString(")")
		}
		return nil
	case "Mod":
		g.buf.WriteString("(")
		g.emitAtom(c.Left)
		g.buf.WriteString(" % ")
		g.emitAtom(c.Right)
		g.buf.WriteString(")")
		return nil
	case "Eq":
		g.buf.WriteString("$eq(")
		g.emitAtom(c.Left)
		g.buf.WriteString(", ")
		g.emitAtom(c.Right)
		g.buf.WriteString(")")
		return nil
	case "Neq":
		g.buf.WriteString("!$eq(")
		g.emitAtom(c.Left)
		g.buf.WriteString(", ")
		g.emitAtom(c.Right)
		g.buf.WriteString(")")
		return nil
	case "Lt":
		g.buf.WriteString("($compare(")
		g.emitAtom(c.Left)
		g.buf.WriteString(", ")
		g.emitAtom(c.Right)
		g.buf.WriteString(") < 0)")
		return nil
	case "Gt":
		g.buf.WriteString("($compare(")
		g.emitAtom(c.Left)
		g.buf.WriteString(", ")
		g.emitAtom(c.Right)
		g.buf.WriteString(") > 0)")
		return nil
	case "Leq":
		g.buf.WriteString("($compare(")
		g.emitAtom(c.Left)
		g.buf.WriteString(", ")
		g.emitAtom(c.Right)
		g.buf.WriteString(") <= 0)")
		return nil
	case "Geq":
		g.buf.WriteString("($compare(")
		g.emitAtom(c.Left)
		g.buf.WriteString(", ")
		g.emitAtom(c.Right)
		g.buf.WriteString(") >= 0)")
		return nil
	case "And":
		g.buf.WriteString("(")
		g.emitAtom(c.Left)
		g.buf.WriteString(" && ")
		g.emitAtom(c.Right)
		g.buf.WriteString(")")
		return nil
	case "Or":
		g.buf.WriteString("(")
		g.emitAtom(c.Left)
		g.buf.WriteString(" || ")
		g.emitAtom(c.Right)
		g.buf.WriteString(")")
		return nil
	case "Concat":
		g.buf.WriteString("(")
		g.emitAtom(c.Left)
		g.buf.WriteString(" + ")
		g.emitAtom(c.Right)
		g.buf.WriteString(")")
		return nil
	case "Cons":
		g.buf.WriteString(`{$tag: "Cons", head: `)
		g.emitAtom(c.Left)
		g.buf.WriteString(", tail: ")
		g.emitAtom(c.Right)
		g.buf.WriteString("}")
		return nil
	}
	return fmt.Errorf("unknown binop: %s", c.Op)
}

// ---------------------------------------------------------------------------
// Lambda / closure
// ---------------------------------------------------------------------------

func (g *jsGen) emitLambda(c ir.CLambda) error {
	fmt.Fprintf(g.buf, "((%s) => {\n", g.local(c.Param))
	g.indent++
	if err := g.emitExprStmt(c.Body, true); err != nil {
		return err
	}
	g.indent--
	for i := 0; i < g.indent; i++ {
		g.buf.WriteString("  ")
	}
	g.buf.WriteString("})")
	return nil
}

// ---------------------------------------------------------------------------
// Records
// ---------------------------------------------------------------------------

func (g *jsGen) emitRecord(c ir.CRecord) error {
	g.buf.WriteString("{")
	for i, f := range c.Fields {
		if i > 0 {
			g.buf.WriteString(", ")
		}
		fmt.Fprintf(g.buf, "%s: ", f.Name)
		g.emitAtom(f.Value)
	}
	g.buf.WriteString("}")
	return nil
}

func (g *jsGen) emitFieldAccess(c ir.CFieldAccess) error {
	g.emitAtom(c.Record)
	fmt.Fprintf(g.buf, ".%s", c.Field)
	return nil
}

func (g *jsGen) emitRecordUpdate(c ir.CRecordUpdate) error {
	// Separate single-field updates from nested updates
	var simple []ir.FieldUpdate
	var nested []ir.FieldUpdate
	for _, u := range c.Updates {
		if len(u.Path) == 1 {
			simple = append(simple, u)
		} else {
			nested = append(nested, u)
		}
	}

	if len(nested) == 0 {
		// Simple case: all single-field updates
		g.buf.WriteString("{...")
		g.emitAtom(c.Record)
		for _, u := range simple {
			fmt.Fprintf(g.buf, ", %s: ", u.Path[0])
			g.emitAtom(u.Value)
		}
		g.buf.WriteString("}")
		return nil
	}

	// Mixed or nested: use an IIFE to handle nested cloning
	g.buf.WriteString("(() => { const __r = {...")
	g.emitAtom(c.Record)
	g.buf.WriteString("}")
	// Apply simple updates
	for _, u := range simple {
		fmt.Fprintf(g.buf, "; __r.%s = ", u.Path[0])
		g.emitAtom(u.Value)
	}
	// Apply nested updates: clone each intermediate level
	for _, u := range nested {
		// Clone intermediate records: __r.a = {...__r.a}, __r.a.b = {...__r.a.b}, etc.
		for i := 0; i < len(u.Path)-1; i++ {
			g.buf.WriteString("; __r")
			for j := 0; j <= i; j++ {
				fmt.Fprintf(g.buf, ".%s", u.Path[j])
			}
			g.buf.WriteString(" = {...__r")
			for j := 0; j <= i; j++ {
				fmt.Fprintf(g.buf, ".%s", u.Path[j])
			}
			g.buf.WriteString("}")
		}
		// Set the leaf field
		g.buf.WriteString("; __r")
		for _, p := range u.Path {
			fmt.Fprintf(g.buf, ".%s", p)
		}
		g.buf.WriteString(" = ")
		g.emitAtom(u.Value)
	}
	g.buf.WriteString("; return __r })()")
	return nil
}

// ---------------------------------------------------------------------------
// Lists
// ---------------------------------------------------------------------------

func (g *jsGen) emitList(c ir.CList) error {
	if len(c.Items) == 0 {
		g.buf.WriteString("null")
		return nil
	}
	// Build cons list from right to left
	g.buf.WriteString(`{$tag: "Cons", head: `)
	g.emitAtom(c.Items[0])
	for i := 1; i < len(c.Items); i++ {
		g.buf.WriteString(`, tail: {$tag: "Cons", head: `)
		g.emitAtom(c.Items[i])
	}
	g.buf.WriteString(", tail: null")
	for i := 1; i < len(c.Items); i++ {
		g.buf.WriteString("}")
	}
	g.buf.WriteString("}")
	return nil
}

// ---------------------------------------------------------------------------
// Tuples
// ---------------------------------------------------------------------------

func (g *jsGen) emitTuple(c ir.CTuple) error {
	if len(c.Items) == 0 {
		g.buf.WriteString("null") // unit
		return nil
	}
	g.buf.WriteString("[")
	for i, item := range c.Items {
		if i > 0 {
			g.buf.WriteString(", ")
		}
		g.emitAtom(item)
	}
	g.buf.WriteString("]")
	return nil
}

// ---------------------------------------------------------------------------
// String interpolation
// ---------------------------------------------------------------------------

func (g *jsGen) emitStringInterp(c ir.CStringInterp) error {
	if len(c.Parts) == 0 {
		g.buf.WriteString(`""`)
		return nil
	}
	if len(c.Parts) == 1 {
		g.buf.WriteString("$display(")
		g.emitAtom(c.Parts[0])
		g.buf.WriteString(")")
		return nil
	}
	parts := make([]string, 0, len(c.Parts))
	for _, p := range c.Parts {
		if s, ok := p.(ir.AString); ok {
			parts = append(parts, fmt.Sprintf("%q", s.Value))
		} else {
			parts = append(parts, fmt.Sprintf("$display(%s)", g.atomStr(p)))
		}
	}
	g.buf.WriteString(strings.Join(parts, " + "))
	return nil
}

// ---------------------------------------------------------------------------
// Pattern matching
// ---------------------------------------------------------------------------

func (g *jsGen) emitMatch(c ir.CMatch, isReturn bool) error {
	scrutVar := g.atomStr(c.Scrutinee)

	for i, arm := range c.Arms {
		cond, bindings := g.patternCondition(scrutVar, arm.Pat)

		if cond == "" || cond == "true" {
			// Unconditional (wildcard, variable)
			if i > 0 {
				g.w("} else {")
			}
			g.indent++
			for _, b := range bindings {
				g.w("const %s = %s;", g.local(b.sym), b.expr)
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
			g.w("if (%s) {", cond)
		} else {
			g.w("} else if (%s) {", cond)
		}
		g.indent++
		for _, b := range bindings {
			g.w("const %s = %s;", g.local(b.sym), b.expr)
		}
		if err := g.emitExprStmt(arm.Body, isReturn); err != nil {
			return err
		}
		g.indent--
	}

	if len(c.Arms) > 0 {
		g.w("} else {")
		g.indent++
		g.w(`throw new Error("non-exhaustive match");`)
		g.indent--
		g.w("}")
	}
	return nil
}

type jsPatBinding struct {
	sym  *symbol.Symbol
	expr string
}

func (g *jsGen) patternCondition(scrutExpr string, pat ir.Pattern) (string, []jsPatBinding) {
	switch p := pat.(type) {
	case ir.PWild:
		return "true", nil

	case ir.PVar:
		return "true", []jsPatBinding{{sym: p.Sym, expr: scrutExpr}}

	case ir.PInt:
		return fmt.Sprintf("$eq(%s, %d)", scrutExpr, p.Value), nil

	case ir.PFloat:
		return fmt.Sprintf("$eq(%s, %g)", scrutExpr, p.Value), nil

	case ir.PString:
		return fmt.Sprintf("$eq(%s, %q)", scrutExpr, p.Value), nil

	case ir.PBool:
		if p.Value {
			return fmt.Sprintf("(%s === true)", scrutExpr), nil
		}
		return fmt.Sprintf("(%s === false)", scrutExpr), nil

	case ir.PUnit:
		return "true", nil

	case ir.PNil:
		return fmt.Sprintf("(%s === null)", scrutExpr), nil

	case ir.PCons:
		cond := fmt.Sprintf("(%s !== null && %s.$tag === \"Cons\")", scrutExpr, scrutExpr)
		headExpr := fmt.Sprintf("%s.head", scrutExpr)
		tailExpr := fmt.Sprintf("%s.tail", scrutExpr)

		headCond, headBindings := g.patternCondition(headExpr, p.Head)
		tailCond, tailBindings := g.patternCondition(tailExpr, p.Tail)

		var allConds []string
		allConds = append(allConds, cond)
		if headCond != "" && headCond != "true" {
			allConds = append(allConds, headCond)
		}
		if tailCond != "" && tailCond != "true" {
			allConds = append(allConds, tailCond)
		}

		var bindings []jsPatBinding
		bindings = append(bindings, headBindings...)
		bindings = append(bindings, tailBindings...)

		return strings.Join(allConds, " && "), bindings

	case ir.PTuple:
		var conds []string
		var bindings []jsPatBinding
		for i, subPat := range p.Pats {
			fieldExpr := fmt.Sprintf("%s[%d]", scrutExpr, i)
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
		var conds []string
		var bindings []jsPatBinding
		conds = append(conds, fmt.Sprintf("(typeof %s === \"object\" && %s !== null && %s.$tag === %q)", scrutExpr, scrutExpr, scrutExpr, p.Sym.Name))

		for i, subPat := range p.Args {
			fieldExpr := fmt.Sprintf("%s._%d", scrutExpr, i)
			c, b := g.patternCondition(fieldExpr, subPat)
			if c != "" && c != "true" {
				conds = append(conds, c)
			}
			bindings = append(bindings, b...)
		}

		return strings.Join(conds, " && "), bindings

	case ir.PRecord:
		var bindings []jsPatBinding
		var conds []string
		for _, f := range p.Fields {
			fieldExpr := fmt.Sprintf("%s.%s", scrutExpr, f.Name)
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

// ---------------------------------------------------------------------------
// Atoms
// ---------------------------------------------------------------------------

func (g *jsGen) emitAtom(a ir.Atom) {
	g.buf.WriteString(g.atomStr(a))
}

func (g *jsGen) atomStr(a ir.Atom) string {
	switch a := a.(type) {
	case ir.AInt:
		return fmt.Sprintf("%d", a.Value)
	case ir.AFloat:
		return fmt.Sprintf("%g", a.Value)
	case ir.AString:
		return fmt.Sprintf("%q", a.Value)
	case ir.ABool:
		if a.Value {
			return "true"
		}
		return "false"
	case ir.AUnit:
		return "null"
	case ir.AImplRef:
		// Static impl method reference (Type:member) — no runtime dispatch.
		impl := g.impls[jsImplKey{a.Method, a.Target}]
		if impl.arity == 0 {
			// Value-bodied member (e.g. decoder = ...) — evaluate it
			return impl.jsName + "()"
		}
		return curried(impl.jsName, impl.arity)
	case ir.AVar:
		return g.varStr(a.Sym)
	}
	return "null"
}

// varStr returns a variable, definition or constructor as a value.
func (g *jsGen) varStr(sym *symbol.Symbol) string {
	if f := jsFunctionFor(sym); f != nil {
		if f.jsName == "" {
			return "((v) => v)"
		}
		return curried(f.jsName, f.arity)
	}
	switch sym.Kind {
	case symbol.Local:
		return g.local(sym)
	case symbol.Method:
		if d := g.dispatch[sym]; d != nil {
			return d.jsName
		}
		// No type has an impl, so nothing can call it
		return `(() => { throw new Error("No trait instance"); })`
	case symbol.Constructor:
		return g.ctorAsValue(g.ctors[sym])
	}
	if fi := g.funcs[sym]; fi != nil {
		return curried(g.names[sym], fi.arity)
	}
	return g.names[sym]
}

// ctorAsValue returns a constructor as a function that takes its arguments one
// by one, or as the value that it stands for if it has none.
func (g *jsGen) ctorAsValue(c *jsCtorInfo) string {
	var fields []string
	if c.fields == nil {
		fields = append(fields, fmt.Sprintf("$tag: %q", c.name))
	}
	fields = append(fields, "$type: "+c.tag)
	for i := range c.arity {
		if c.fields != nil {
			fields = append(fields, fmt.Sprintf("%s: a%d", c.fields[i], i))
		} else {
			fields = append(fields, fmt.Sprintf("_%d: a%d", i, i))
		}
	}
	if c.arity == 0 {
		return "{" + strings.Join(fields, ", ") + "}"
	}
	result := "({" + strings.Join(fields, ", ") + "})"
	for i := c.arity - 1; i >= 0; i-- {
		result = fmt.Sprintf("((a%d) => %s)", i, result)
	}
	return result
}

// isReceiveCall checks if a CExpr is a call of receive in Std:Process.
func isReceiveCall(c ir.CExpr) bool {
	if app, ok := c.(ir.CApp); ok {
		if v, ok := app.Func.(ir.AVar); ok {
			return v.Sym.IsStd("Process", "receive")
		}
	}
	return false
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
