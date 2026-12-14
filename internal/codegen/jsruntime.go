package codegen

import (
	"fmt"
	"strings"
)

// This file holds the runtime of the JavaScript backend: functions that are part of each program that needs
// them. Their names start with $, which no definition of Rex has.

// jsCore is for every program.
const jsCore = `// () is undefined, and [] is null. Companion files can also give null for ().

function $listOf(items) {
  let list = null;
  for (let i = items.length - 1; i >= 0; i--) list = {$tag: "Cons", head: items[i], tail: list};
  return list;
}

// A failure is an exception that has the line to print as its message. Whatever else is thrown comes from
// a companion file, or from JavaScript itself.
function $fail(line, byZero) { throw Object.assign(new Error(line), {isRexFailure: true, byZero}); }
function $error(msg) { $fail("error: " + msg); }
function $todo(msg) { $fail("TODO: " + msg); }
function $assert(is, at) { if (is !== true) $fail("assert failed at " + at); } // a companion can return undefined
function $missing(name) { return () => $error(name + " is not available on the browser target"); }

// $describe returns what to print about an exception.
function $describe(e) {
  const text = String(e?.isRexFailure ? e.message : e), stack = e?.stack;
  if (e?.isRexFailure) return text;
  if (/^(RangeError: Maximum call stack|InternalError: too much recursion)/.test(text)) return "error: the recursion is too deep";
  return !stack || stack.startsWith(text) ? stack || text : text + "\n" + stack;
}

// $catch runs something. If it fails, it returns what to print, and otherwise "".
function $catch(run) {
  try { run(); return ""; } catch (e) { return $describe(e); }
}

// $constant works out a constant when the program starts. If one fails, the program ends before main, so there is
// no need for those after it.
let $broken = "";
function $constant(work) {
  let value;
  if ($broken === "") $broken = $catch(() => { value = work(); });
  return value;
}

let $ended = false; // in a browser the page is still there then

// $program runs main and returns the exit code.
function $program(main) {
  let code = 1;
  const failed = $broken || $catch(() => { code = main(); });
  if (failed) {
    console.error(failed);
    $ended = true;
  }
  return code;
}

// $exit ends the process once everything is printed, also if a timer is still running. A page stays.
function $exit(code) {
  if (typeof document !== "undefined" || typeof process === "undefined") return;
  $ended = true;
  process.stdout.write("", () => process.stderr.write("", () => process.exit(code)));
}

function $write(text) { console.log(text); }
function $writeLine(text) { console.log(text); }
function $showInt(v) { return String(v); }
function $showFloat(v) {
  if (Object.is(v, -0)) return "-0.0";
  return Number.isInteger(v) && Math.abs(v) < 1e21 ? v + ".0" : String(v);
}
function $not(v) { return !v; }
function $div(a, b) { return b === 0 ? $fail("error: division by zero", "DivisionByZero") : Math.trunc(a / b); }
function $mod(a, b) { return b === 0 ? $fail("error: modulo by zero", "ModuloByZero") : a % b; }

`

// jsTry is Std:Result.try.
const jsTry = `function $try(f) {
  try { return {$tag: "Ok", _0: f(undefined)}; } catch (e) { return $byZero(e); }
}
function $byZero(e) {
  if (e?.byZero) return {$tag: "Err", _0: {$tag: e.byZero}};
  throw e;
}

`

// jsNum holds the dictionaries of Num, for arithmetic on a type that the code does not know.
const jsNum = `const $intNum = {
  add: (a, b) => a + b, sub: (a, b) => a - b, mul: (a, b) => a * b, div: $div,
  neg: (a) => -a, fromInt: (n) => n,
};
const $floatNum = { ...$intNum, div: (a, b) => a / b, fromInt: (n) => n + 0 }; // an Int can be -0

`

func (g *jsGen) emitRuntimeHelpers() string {
	var b strings.Builder
	b.WriteString(jsCore)
	if g.usesTry {
		b.WriteString(jsTry)
	}
	if g.usesNum {
		b.WriteString(jsNum)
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
