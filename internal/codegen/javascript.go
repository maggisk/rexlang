// Package codegen — JavaScript backend.
//
// EmitJS converts an IR program into a JavaScript source file. The output is a
// standalone Node.js script that can be run with `node`.
package codegen

import (
	"fmt"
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
		traits:      map[*symbol.Symbol]ir.DTrait{},
		never:       map[*symbol.Symbol]string{},
		impls:       map[*ir.Impl]string{},
		returnsUnit: map[*symbol.Symbol]bool{},
		notJoined:   map[*ir.FuncGroup]bool{},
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
	"IO":     {"println": "$println", "print": "$print"},
	"String": {"toString": "$display"},
	"Process": {
		"spawn": "$spawn", "send": "$send", "receive": "$receive", "call": "$call",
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

// isInRuntime reports whether this file implements an external itself.
func isInRuntime(s *symbol.Symbol) bool {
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
	traits map[*symbol.Symbol]ir.DTrait
	never  map[*symbol.Symbol]string // by the trait: the dictionary for a type without values
	impls  map[*ir.Impl]string       // the class of the dictionaries of an impl
	// Functions in companion files with the result (). They can return anything, such as null
	returnsUnit map[*symbol.Symbol]bool
	loops       []*loop                // those of the function that is being emitted which are around this place
	labels      int                    // how many there are
	notJoined   map[*ir.FuncGroup]bool // see areFunctions

	usesConcurrency bool // of Std:Process
	usesJsFfi       bool // of Std:Js
	usesNum         bool // a dictionary of Num
	companions      []JSCompanion
	imports         []companionImport // one for each companion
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
	body.WriteString(g.emitRuntimeHelpers())
	if g.testMode {
		body.WriteString(g.emitMissingExternals(prog))
	}
	g.buf = body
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
			if g.testMode {
				g.emitDTest(d)
			}
		}
	}
	start := ""
	if g.testMode {
		g.emitTestRunner()
	} else {
		start = g.callStr(*prog.Start, []string{"null"}) // a browser has no arguments
	}

	// Phase 3: wrap in module format
	return g.wrapModule(body.String(), start)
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

	case "cjs":
		companions, err := g.inlineCompanions()
		return fmt.Sprintf("\"use strict\";\n\n%s%s\nmodule.exports = { main: () => %s };\n", companions, body, start), err

	default:
		// global or global:Name — IIFE mode
		name := "Rex"
		if rest, ok := strings.CutPrefix(mode, "global:"); ok {
			name = rest
		}
		companions, err := g.inlineCompanions()
		return fmt.Sprintf("const %s = (() => {\n\"use strict\";\n\n%s%s\nreturn { main: () => %s };\n})();\n%s.main();\n",
			name, companions, body, start, name), err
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
					g.global(f.Sym, "$"+implName(f.Impl.Decl.Trait, f.Impl.Decl.Target, f.Method))
				} else {
					g.global(f.Sym, jsDefinitionName(f.Sym))
				}
				g.funcs[f.Sym] = f
			}

		case ir.DType:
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
			g.usesNum = g.usesNum || d.Trait == symbol.Num

		case ir.DExternal:
			if !isInRuntime(d.Sym) {
				g.global(d.Sym, jsDefinitionName(d.Sym))
				g.returnsUnit[d.Sym] = isType(resultOf(d.Scheme.Ty), symbol.Unit)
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
// of the externals. Like those of the program, they take all their arguments at once.
func (g *jsGen) useCompanions(prog *ir.Program) {
	for _, c := range g.companions {
		var imp companionImport
		for _, d := range prog.Decls {
			if ext, ok := d.(ir.DExternal); ok && ext.Sym.Module == c.Module && !isInRuntime(ext.Sym) {
				imp.functions = append(imp.functions, ext.Sym.Name)
				imp.names = append(imp.names, g.names[ext.Sym])
			}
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

// ---------------------------------------------------------------------------
// Runtime helpers
// ---------------------------------------------------------------------------

func (g *jsGen) emitRuntimeHelpers() string {
	var b strings.Builder

	// () is undefined, and [] is null. Companion files can also give null for ().

	// A constructor of a program can be called Cons too, but its values have no tail.
	b.WriteString(`function $isCons(v) { return v.$tag === "Cons" && "tail" in v; }

`)

	// $eq: structural equality of two values of one type. Values from companion files can
	// have a $type, which does not count.
	b.WriteString(`function $eq(a, b) {
  if (a === b) return true;
  if (a == null || b == null) return a == b;
  if (typeof a !== "object" || typeof b !== "object" || a.$tag !== b.$tag) return false;
  if (Array.isArray(a) && a.length !== b.length) return false;
  for (const k of Object.keys(a)) { if (k !== "$type" && !$eq(a[k], b[k])) return false; }
  return true;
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

	b.WriteString(`function $listOf(items) {
  let list = null;
  for (let i = items.length - 1; i >= 0; i--) list = {$tag: "Cons", head: items[i], tail: list};
  return list;
}

`)

	// $display: convert any value to string
	b.WriteString(`function $display(v) {
  if (v === undefined) return "()";
  if (v === null) return "[]";
  if (typeof v === "string") return v;
  if (typeof v === "boolean") return v ? "true" : "false";
  if (Array.isArray(v)) return "(" + v.map($display).join(", ") + ")";
  if (typeof v === "object") {
    if ($isCons(v)) {
      const items = [];
      let cur = v;
      while (cur !== null) { items.push($display(cur.head)); cur = cur.tail; }
      return "[" + items.join(", ") + "]";
    }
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

	// Builtins
	b.WriteString(`function $println(v) { console.log($display(v)); return v; }
function $print(v) { console.log($display(v)); return v; }`)
	b.WriteString(`
function $showInt(v) { return String(v); }
function $showFloat(v) {
  if (Object.is(v, -0)) return "-0.0";
  return Number.isInteger(v) && Math.abs(v) < 1e21 ? v + ".0" : String(v);
}
function $not(v) { return !v; }
`)
	errorMsg := `typeof msg === "string" ? msg : $display(msg)`
	if g.testMode {
		errorMsg = `"error: " + msg` // what a failing native test prints
	}
	fmt.Fprintf(&b, `function $error(msg) { throw new Error(%s); }
function $todo(msg) { throw new Error("TODO: " + (typeof msg === "string" ? msg : $display(msg))); }

`, errorMsg)

	if g.usesNum {
		// Arithmetic on a type that the code does not know: the dictionaries of Num
		b.WriteString(`const $intNum = {
  add: (a, b) => a + b, sub: (a, b) => a - b, mul: (a, b) => a * b, div: (a, b) => Math.trunc(a / b),
  neg: (a) => -a, fromInt: (n) => n,
};
const $floatNum = { ...$intNum, div: (a, b) => a / b, fromInt: (n) => n + 0 }; // an Int can be -0

`)
	}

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
  while (lst !== null) { arr.push(lst.head); lst = lst.tail; }
  return arr;
}
function $jsOk(v) { return {$tag: "Ok", _0: v}; }
function $jsErr(msg) { return {$tag: "Err", _0: msg}; }
function $jsGlobal(name) {
  try { const v = globalThis[name]; if (v === undefined) return $jsErr("global not found: " + name); return $jsOk(v); }
  catch(e) { return $jsErr(e.message); }
}
function $jsGet(prop, obj) {
  try { return $jsOk(obj[prop]); }
  catch(e) { return $jsErr(e.message); }
}
function $jsSet(prop, obj, val) {
  try { obj[prop] = val; return $jsOk(undefined); }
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
function $jsFromInt(n) { return n + 0; } // an Int can be -0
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
