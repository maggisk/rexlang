// The runtime of every program for a browser. A program only gets the functions that it needs, without their comments:
// see jsruntime.go. Each definition starts at the beginning of a line.
//
// () is undefined, and [] is null. Companion files can also give null for ().

function $listOf(items) {
  let list = null;
  for (let i = items.length - 1; i >= 0; i--) list = {$tag: "Cons", head: items[i], tail: list};
  return list;
}

// $oneByOne returns a function that takes n arguments one by one, for one that takes them together. The same function value can be
// used several times, so what it has got so far is a list.
function $oneByOne(n, f, given = null) {
  return a => {
    const all = {a, given};
    if (n > 1) return $oneByOne(n - 1, f, all);
    const args = [];
    for (let at = all; at !== null; at = at.given) args.push(at.a);
    return f(...args.reverse());
  };
}

// A failure is an exception that has the line to print as its message. Whatever else is thrown comes from
// a companion file, or from JavaScript itself.
function $failure(line, at, byZero) { return Object.assign(new Error(line), {isRexFailure: true, at, byZero}); }
function $fail(line, at, byZero) { throw $failure(line, at, byZero); }
function $error(msg, at) { $fail("error: " + msg, at); }
function $todo(msg, at) { $fail("TODO: " + msg, at); }
function $assert(is, at, left, right) { // left and right are the values that it compares, if they are known
  if (is === true) return; // a companion can return undefined
  $fail("assert failed at " + at + (left === undefined ? "" : "\n    left:  " + left + "\n    right: " + right));
}

// $quoted returns a text for a message, so that one can see where it ends and what is in it.
function $quoted(text) {
  const as = {"\\": "\\\\", '"': '\\"', "\n": "\\n", "\r": "\\r", "\t": "\\t"};
  return '"' + text.replace(/[\\"\n\r\t]/g, (c) => as[c]) + '"';
}

// $describe returns what to print about an exception.
function $describe(e) {
  const text = String(e?.isRexFailure ? e.message : e), stack = e?.stack;
  if (e?.isRexFailure) return e.at ? text + " (" + e.at + ")" : text;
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

// $report says that main has failed, and with it the program.
function $report(failed) {
  $complain(failed);
  $ended = true;
  return 1;
}

// $exit ends the process once everything is printed, also if a timer is still running. A page stays.
const $hasPage = typeof document !== "undefined" || typeof process === "undefined";
function $exit(code) {
  if ($hasPage) return;
  $ended = true;
  process.stdout.write("", () => process.stderr.write("", () => process.exit(code & 255))); // Node.js refuses a large number
}

// ---- print and println. A console has only lines, so there the start of one waits for its end. If the program has nothing to do
// any more, it is shown as it is. $first is the next task of a program with actors.

const $stdout = typeof process === "undefined" ? undefined : process.stdout;
let $line = ""; // what waits
let $showsSoon = false;
function $write(text) {
  if ($stdout?.write) return $stdout.write(text);
  const end = text.lastIndexOf("\n");
  if (end >= 0) $writeLine(text.slice(0, end));
  $line += text.slice(end + 1);
  if (!$showsSoon) setTimeout($showWhenIdle, 0);
  $showsSoon = true;
}
function $writeLine(text) {
  console.log($line + text);
  $line = "";
}
function $showWhenIdle() {
  $showsSoon = $first !== null;
  if ($showsSoon) setTimeout($showWhenIdle, 0); else $showLine();
}
function $showLine() {
  if ($line !== "") $writeLine("");
}

// $complain prints a line about something that has failed.
function $complain(line) {
  $showLine();
  console.error(line);
}

function $showInt(v) { return String(v); }
function $showFloat(v) {
  if (Object.is(v, -0)) return "-0.0";
  return Number.isInteger(v) && Math.abs(v) < 1e21 ? v + ".0" : String(v);
}
function $not(v) { return !v; }

// $less compares two strings by their code points, as everywhere in Rex. JavaScript compares units, and what is above U+FFFF has two that
// are smaller than those from U+E000 on. That only matters if both strings have a unit from U+D800 on. Looking for one takes far less
// time than a loop over all units. Sorting and Std:Map often compare the same string several times, so this keeps the last answer.
const $upper = /[\ud800-\uffff]/;
let $asked = "";
let $hasUpper = false;
function $less(a, b) {
  if (a.length > 1000) { // the first difference decides, so what comes far after it does not matter
    let n = 250;
    while (n < a.length && a.slice(0, n) === b.slice(0, n)) n *= 4;
    a = a.slice(0, n);
    b = b.slice(0, n + 1); // it can be longer than a
  }
  if (a !== $asked) {
    $hasUpper = $upper.test(a);
    $asked = a;
  }
  return $hasUpper ? $lessByPoints(a, b) : a < b;
}
function $lessByPoints(a, b) {
  const n = Math.min(a.length, b.length);
  let i = 0;
  while (i < n && a.charCodeAt(i) === b.charCodeAt(i)) i++;
  if (i === n) return a.length < b.length;
  const x = a.charCodeAt(i), y = b.charCodeAt(i), isHalf = (c) => c >= 0xd800 && c < 0xe000;
  return isHalf(x) === isHalf(y) ? x < y : isHalf(y);
}
function $div(a, b, at) { return b === 0 ? $fail("error: division by zero", at, "DivisionByZero") : Math.trunc(a / b); }
function $mod(a, b, at) { return b === 0 ? $fail("error: modulo by zero", at, "ModuloByZero") : a % b; }

// $program runs main in a program without actors. It returns the exit code. isAlone says that nobody else has called it.
function $program(main, isAlone) {
  let code;
  const failed = $broken || $catch(() => { code = main(); });
  if (failed) code = $report(failed);
  if (isAlone) $exit(code);
  return code;
}

// ---- Std:Result.try. The second is for a function that may wait for a message

function $try(f) {
  try { return {$tag: "Ok", _0: f(undefined)}; } catch (e) { return $byZero(e); }
}
function $byZero(e) {
  if (e?.byZero) return {$tag: "Err", _0: {$tag: e.byZero}};
  throw e;
}
function* $tryWaiting(f) {
  try { return {$tag: "Ok", _0: f.$gen ? yield f.$gen(undefined) : f(undefined)}; } catch (e) { return $byZero(e); }
}

// ---- the dictionaries of Num, for arithmetic on a type that the code does not know

const $intNum = {
  add: (a, b) => a + b, sub: (a, b) => a - b, mul: (a, b) => a * b, div: $div,
  neg: (a) => -a, fromInt: (n) => n,
};
const $floatNum = { ...$intNum, div: (a, b) => a / b, fromInt: (n) => n + 0 }; // an Int can be -0

// ---- Std:Js. What JavaScript throws becomes an Err. But a failure of the program stays one, also if JavaScript has called the
// function that failed. Everything that ends such a function counts, see $jsCallback

let $isCalled = false; // the program has called JavaScript, and that has not returned yet
let $thrown = {}; // what a callback threw at such a time. At first something that nobody throws

function $listToArray(lst) {
  const arr = [];
  while (lst !== null) { arr.push(lst.head); lst = lst.tail; }
  return arr;
}
function $jsOk(v) { return {$tag: "Ok", _0: v}; }
function $jsErr(msg) { return {$tag: "Err", _0: msg}; }
function $jsTry(get) {
  const outer = $isCalled;
  $isCalled = true;
  try { return $jsOk(get()); } catch (e) {
    if (e?.isRexFailure || e === $thrown) throw e;
    return $jsErr(e.message);
  } finally { $isCalled = outer; }
}
function $jsGlobal(name) {
  return $jsTry(() => globalThis[name] ?? (globalThis[name] === undefined ? $jsNotFound("global", name) : null));
}
function $jsNotFound(what, name) { throw new Error(what + " not found: " + name); }
function $jsGet(prop, obj) { return $jsTry(() => obj[prop]); }
function $jsSet(prop, obj, val) { return $jsTry(() => { obj[prop] = val; }); }
function $jsCall(method, args, obj) { return $jsTry(() => obj[method](...$listToArray(args))); }
function $jsNew(name, args) {
  return $jsTry(() => new (globalThis[name] || $jsNotFound("constructor", name))(...$listToArray(args)));
}

// $jsCallback makes a function for JavaScript. If the program has called JavaScript itself, and that calls the function at once, a failure
// goes through it to who called. Otherwise this is an event: it says what has failed, and the page goes on (16).
function $jsCallback(f) {
  return (value) => {
    if ($ended) return;
    try { return f(value === undefined ? null : value); } catch (e) {
      if (!$isCalled) return $complain("in an event handler: " + $describe(e));
      $thrown = e;
      throw e;
    }
  };
}

// $calls makes a function of a companion file one that says when it runs, for programs that have callbacks.
function $calls(f) {
  return (...args) => {
    const outer = $isCalled;
    $isCalled = true;
    try { return f(...args); } finally { $isCalled = outer; }
  };
}
function $jsFromInt(n) { return n + 0; } // an Int can be -0
function $jsIs(isRight, what, v) { return isRight ? $jsOk(v) : $jsErr("expected " + what + ", got " + typeof v); }
function $jsToString(v) { return $jsIs(typeof v === "string", "string", v); }
function $jsToInt(v) { return $jsIs(Number.isInteger(v), "integer", v); }
function $jsToFloat(v) { return $jsIs(typeof v === "number", "number", v); }
function $jsToBool(v) { return $jsIs(typeof v === "boolean", "boolean", v); }

// $listen is for programs with callbacks or with companion files that are not of the standard library. An event can call a
// function that such a file has got from the program, and that can fail too. And if the program itself starts an event, as with
// jsCall "click", the page does not let a failure of its handler through. Nor does a Promise, also without a page.
function $listen() {
  if (!$hasPage) {
    const mark = Symbol.for("rex.rejected"); // one listens for all programs of Rex in this process
    if (!process[mark]) process[mark] = process.on("unhandledRejection", $rejected);
    return;
  }
  if (typeof addEventListener !== "function") return;
  for (const type of ["error", "unhandledrejection"]) addEventListener(type, (event) => {
    const e = event.error ?? event.reason;
    if (!e?.isRexFailure) return; // the browser shows it
    $complain("in an event handler: " + $describe(e));
    event.preventDefault();
  });
}

// $rejected gets what nobody has handled in a Promise in Node.js. What is no failure of the program is rejected once more while this does not
// listen, so Node.js does with it whatever it does in other programs. That comes after all that wait at this moment, and in the same order.
// If somebody else listens, they have got it already.
const $rejections = [];
function $rejected(e) {
  if (e?.isRexFailure) return $complain("in an event handler: " + $describe(e));
  if (process.listenerCount("unhandledRejection") > 1 || $rejections.push(e) > 1) return;
  process.nextTick(() => {
    process.off("unhandledRejection", $rejected);
    for (const e of $rejections.splice(0)) Promise.reject(e);
    setImmediate(() => process.on("unhandledRejection", $rejected));
  });
}
