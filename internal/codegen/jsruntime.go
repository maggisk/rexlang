package codegen

import (
	"slices"
	"strings"

	"github.com/maggisk/rexlang/internal/symbol"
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
function $failure(line, byZero) { return Object.assign(new Error(line), {isRexFailure: true, byZero}); }
function $fail(line, byZero) { throw $failure(line, byZero); }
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

// $report says that main has failed, and with it the program.
function $report(failed) {
  console.error(failed);
  $ended = true;
  return 1;
}

// $exit ends the process once everything is printed, also if a timer is still running. A page stays.
const $hasPage = typeof document !== "undefined" || typeof process === "undefined";
function $exit(code) {
  if ($hasPage) return;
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

// jsProgram starts a program without actors. It returns the exit code of main. isAlone says that nobody else has
// called it.
const jsProgram = `function $program(main, isAlone) {
  let code;
  const failed = $broken || $catch(() => { code = main(); });
  if (failed) code = $report(failed);
  if (isAlone) $exit(code);
  return code;
}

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

// jsTryWaiting is the same for a function that may wait for a message.
const jsTryWaiting = `function* $tryWaiting(f) {
  try { return {$tag: "Ok", _0: f.gen ? yield f.gen(undefined) : f(undefined)}; } catch (e) { return $byZero(e); }
}

`

// jsNum holds the dictionaries of Num, for arithmetic on a type that the code does not know.
const jsNum = `const $intNum = {
  add: (a, b) => a + b, sub: (a, b) => a - b, mul: (a, b) => a * b, div: $div,
  neg: (a) => -a, fromInt: (n) => n,
};
const $floatNum = { ...$intNum, div: (a, b) => a / b, fromInt: (n) => n + 0 }; // an Int can be -0

`

// jsFfi holds the functions of Std:Js. What JavaScript throws becomes an Err, but a failure of the program stays one.
const jsFfi = `function $listToArray(lst) {
  const arr = [];
  while (lst !== null) { arr.push(lst.head); lst = lst.tail; }
  return arr;
}
function $jsOk(v) { return {$tag: "Ok", _0: v}; }
function $jsErr(msg) { return {$tag: "Err", _0: msg}; }
function $jsTry(get) {
  try { return $jsOk(get()); } catch (e) {
    if (e?.isRexFailure) throw e;
    return $jsErr(e.message);
  }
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

// An event calls f. If that fails, it says so, and the page goes on.
function $jsCallback(f) {
  return (value) => {
    if ($ended) return;
    try { return f(value === undefined ? null : value); } catch (e) { console.error("in an event handler: " + $describe(e)); }
  };
}
function $jsFromInt(n) { return n + 0; } // an Int can be -0
function $jsIs(isRight, what, v) { return isRight ? $jsOk(v) : $jsErr("expected " + what + ", got " + typeof v); }
function $jsToString(v) { return $jsIs(typeof v === "string", "string", v); }
function $jsToInt(v) { return $jsIs(Number.isInteger(v), "integer", v); }
function $jsToFloat(v) { return $jsIs(typeof v === "number", "number", v); }
function $jsToBool(v) { return $jsIs(typeof v === "boolean", "boolean", v); }

`

// jsCompanionEvents is for programs with companion files that are not of the standard library. An event can call a
// function that such a file has got from the program, and that can fail too.
const jsCompanionEvents = `if ($hasPage && typeof addEventListener === "function") for (const type of ["error", "unhandledrejection"]) {
  addEventListener(type, (event) => {
    const e = event.error ?? event.reason;
    if (!e?.isRexFailure) return; // the browser shows it
    console.error("in an event handler: " + $describe(e));
    event.preventDefault();
  });
}

`

// jsActors runs actors. The numbers in the comments are the rules in docs/actors-spec.md.
//
// What may wait for a message is a generator (ir.Waiting finds it). It yields another generator to call that, and
// nothing to wait. A task is a stack of these, so waiting takes the same time however deep it happens, and
// recursion uses no stack. What cannot wait is a plain function, as everywhere else.
//
// A function value that may wait is made by $fn: a plain function for JavaScript to call, with the generator
// function as its property gen. The code of the program asks for that and uses it.
const jsActors = `const $none = []; // for who has nothing yet, so that a new actor takes little room. Nobody changes it

class $Pid { // the address of an actor, or of who waits for the answer to a call
  constructor(task) {
    this.task = task;
    this.messages = $none; // those before next are gone
    this.next = 0;
    this.ended = false;
    this.calls = null; // a list of the replies of calls that wait for this actor
    this.target = null; // for a reply: who should answer, and its neighbours in that list
    this.beforeCall = null;
    this.nextCall = null;
    this.monitors = null; // those with this as target
    this.monitoring = null; // and as watcher
  }
  send(msg) { $send(this, msg); } // for companion files
}

class $Task {
  constructor(gen, pid, end) {
    this.gen = gen;
    this.callers = $none; // the generators that wait for gen
    this.pid = pid; // null if this is no actor
    this.end = end; // gets whether it has failed, the error or the result, and the task
    this.at = null; // the pid that it waits for a message to
    this.waits = ""; // the function that does so
    this.value = undefined; // what it goes on with
    this.isError = false; // this is thrown
    this.after = null; // the next one in the queue
  }
}

const $waits = undefined, $tailCall = {}, $gone = {}, $late = {};
const $mostMessages = 1000; // that an actor takes before the others get a turn
const $slice = 50; // milliseconds after which the page gets one
let $task = null; // that runs now
let $left = 0; // how many messages it can still take
let $isRunning = true; // some task runs, or the program has not started
let $first = null, $last = null; // tasks that can go on
let $isLater = false; // $run was asked to go on later

function $fn(gen) {
  const f = (x) => $now(gen(x));
  f.gen = gen;
  return f;
}

// $tail is the last thing that a generator returns: another one takes its place.
let $next = null;
function $tail(gen) {
  $next = gen;
  return $tailCall;
}

function* $plain(f, x) { return f(x); }

// $step runs a task until it waits or ends.
function $step(task) {
  const outer = $task, left = $left;
  $task = task;
  $left = $mostMessages;
  let { gen, value, isError } = task;
  task.value = undefined;
  task.isError = false;
  for (;;) {
    let step;
    try {
      step = isError ? gen.throw(value) : gen.next(value);
      isError = false;
    } catch (e) {
      value = e;
      isError = true;
      if (task.callers.length > 0) { gen = task.callers.pop(); continue; }
      break;
    }
    if (!step.done) {
      if (step.value === $waits) { task.gen = gen; break; }
      if (task.callers === $none) task.callers = [];
      task.callers.push(gen);
      gen = step.value;
      value = undefined;
    } else if (step.value === $tailCall) {
      gen = $next;
      value = undefined;
    } else {
      value = step.value;
      if (task.callers.length === 0) { gen = null; break; }
      gen = task.callers.pop();
    }
  }
  if (isError || gen === null) {
    task.gen = null;
    task.end(isError, value, task);
  }
  $task = outer;
  $left = left;
}

function $queue(task) {
  if ($last === null) $first = task; else $last.after = task;
  $last = task;
}

function $dequeue() {
  const task = $first;
  $first = task.after;
  task.after = null;
  if ($first === null) $last = null;
  return task;
}

// $wake lets a task go on that waits.
function $wake(task, value) {
  task.at = null;
  task.value = value;
  $queue(task);
}

// $run runs all tasks until everybody waits. An event calls this, so it is all done before that returns. If it takes
// long, the rest comes later.
function $run() {
  if ($isRunning) return;
  $isRunning = true;
  const end = Date.now() + $slice;
  while ($first !== null && !$ended) {
    $step($dequeue());
    if (Date.now() > end && $first !== null) {
      if (!$isLater) setTimeout(() => { $isLater = false; $run(); }, 0);
      $isLater = true;
      break;
    }
  }
  $isRunning = false;
}

// $now runs a function of the program that may wait although JavaScript has called it (15). It cannot return before
// the function does, so all that the function can wait for is what other tasks do now.
function $now(gen) {
  if ($ended) return;
  let isDone = false, isError, result;
  const task = new $Task(gen, null, (failed, value) => { isDone = true; isError = failed; result = value; });
  const wasRunning = $isRunning;
  $isRunning = true;
  $step(task);
  while (!isDone) {
    if ($first === null) { // nobody does anything
      $giveUp(task.at);
      task.isError = true;
      $wake(task, $failure("error: " + task.waits + " cannot wait here, because JavaScript called this code and has to go on first"));
    }
    $step($dequeue());
  }
  $isRunning = wasRunning;
  $run();
  if (isError) throw result;
  return result;
}

// ---- mailboxes

function $send(pid, msg) {
  if (pid.ended) return;
  if (pid.task.at === pid) {
    $wake(pid.task, msg);
  } else {
    if (pid.messages === $none) pid.messages = [];
    pid.messages.push(msg);
  }
  if (!$isRunning) $run();
}

function $take(pid) {
  const msg = pid.messages[pid.next];
  pid.messages[pid.next++] = undefined;
  if (pid.next === pid.messages.length) {
    pid.messages.length = pid.next = 0;
  } else if (pid.next > 1000 && pid.next * 2 > pid.messages.length) {
    pid.messages.splice(0, pid.next);
    pid.next = 0;
  }
  return msg;
}

function $own(me, name) {
  if (me !== $task.pid) $error(name + " got the pid of another actor. Only an actor itself can take messages out of its mailbox");
}

// A receive is ($has(me) ? $take(me) : yield). $has says that there is a message, or that the task waits for one.
function $has(me) {
  $own(me, "receive");
  const isThere = me.messages.length > me.next;
  if (isThere && --$left > 0) return true;
  if (isThere) $wake($task, $take(me)); // in its next turn
  else $task.at = me;
  return false;
}

function* $receive(me) { return $has(me) ? $take(me) : yield; }

function* $receiveTimeout(me, ms) {
  $own(me, "receiveTimeout");
  if (--$left <= 0) { // it could ask again and again
    $wake($task, undefined);
    yield;
  }
  if (me.messages.length > me.next) return {$tag: "Just", _0: $take(me)};
  if (ms <= 0) return {$tag: "Nothing"};
  const task = $task;
  let timer;
  const wait = () => { // setTimeout can only count to 2^31
    const part = Math.min(ms, 2 ** 31 - 1);
    ms -= part;
    timer = setTimeout(() => {
      if (ms > 0) return wait();
      $wake(task, $late);
      $run();
    }, part);
  };
  wait();
  task.at = me;
  const msg = yield;
  clearTimeout(timer);
  return msg === $late ? {$tag: "Nothing"} : {$tag: "Just", _0: msg};
}

// ---- calls

// $ask sends the message of a call. It returns whether the task has to wait for the answer.
function $ask(target, reply, msg, name) {
  $send(target, msg);
  if (reply.messages.length > 0 || target.ended) return false;
  reply.target = target;
  reply.nextCall = target.calls;
  if (target.calls !== null) target.calls.beforeCall = reply;
  target.calls = reply;
  $task.at = reply;
  $task.waits = name;
  return true;
}

// $answer ends a call. It returns the answer, or $gone. msg is what the task has got if it waited.
function $answer(reply, hasWaited, msg) {
  if (!hasWaited) msg = reply.messages.length > 0 ? reply.messages[0] : $gone;
  $giveUp(reply);
  return msg;
}

// $giveUp ends the wait for an answer.
function $giveUp(reply) {
  const { target, beforeCall, nextCall } = reply;
  if (target !== null && !target.ended) {
    if (beforeCall !== null) beforeCall.nextCall = nextCall; else target.calls = nextCall;
    if (nextCall !== null) nextCall.beforeCall = beforeCall;
  }
  $endPid(reply);
}

function* $call(target, f) {
  const reply = new $Pid($task), msg = f.gen ? yield f.gen(reply) : f(reply);
  const waits = $ask(target, reply, msg, "call");
  const answer = $answer(reply, waits, waits ? yield : undefined);
  if (answer === $gone) $error("call got no answer, because the actor has ended");
  return answer;
}

function* $tryCall(target, f) {
  const reply = new $Pid($task), msg = f.gen ? yield f.gen(reply) : f(reply);
  const waits = $ask(target, reply, msg, "tryCall");
  const answer = $answer(reply, waits, waits ? yield : undefined);
  return answer === $gone ? {$tag: "Err", _0: {$tag: "ActorDied"}} : {$tag: "Ok", _0: answer};
}

// ---- start and end

function $endActor(isError, value, task) {
  if (isError) console.error("in an actor: " + $describe(value));
  $endPid(task.pid);
}

function $spawn(f) {
  const task = new $Task(null, null, $endActor);
  task.pid = new $Pid(task);
  task.gen = f.gen ? f.gen(task.pid) : $plain(f, task.pid);
  $queue(task);
  if (!$isRunning) $run();
  return task.pid;
}

// $endPid is what happens once an actor has ended, or the call that a reply is for.
function $endPid(pid) {
  const { calls, monitors, monitoring } = pid;
  pid.ended = true;
  pid.task = pid.messages = pid.calls = pid.monitors = pid.monitoring = null;
  for (let reply = calls; reply !== null; reply = reply.nextCall) if (reply.task.at === reply) $wake(reply.task, $gone);
  if (monitors !== null) for (const m of monitors) { m.watcher.monitoring.delete(m); $send(m.watcher, m.msg); }
  if (monitoring !== null) for (const m of monitoring) m.target.monitors.delete(m);
}

function $monitor(watcher, target, msg) {
  if (watcher.ended) return;
  if (target.ended) return $send(watcher, msg);
  const m = { watcher, target, msg };
  (target.monitors ??= new Set()).add(m);
  (watcher.monitoring ??= new Set()).add(m);
}

// ---- the program

let $main = null; // the task that has to end, until it does

// $start runs main or a test. end is as for a task.
function $start(gen, end) {
  $main = new $Task(gen, null, (isError, value) => { $main = null; end(isError, value); });
  $queue($main);
  $isRunning = false;
  $run();
}

// If main waits, and Node.js has nothing more to do, nothing can wake it (14). In a page there can be another event.
if (!$hasPage) process.on("beforeExit", () => {
  if ($main === null) return;
  $giveUp($main.at);
  $main.at = null;
  $main.end(true, $failure("error: " + $main.waits + " waits for an answer that cannot come, because everything else waits too"));
});

`

// jsActorProgram starts a program with actors. main is a generator function. The result is the exit code if main has
// returned already.
const jsActorProgram = `function $program(main, isAlone) {
  let code;
  const end = (failed, value) => {
    code = failed ? $report(failed) : value;
    if (isAlone) $exit(code);
  };
  if ($broken) end($broken); else $start(main(), (isError, value) => end(isError ? $describe(value) : "", value));
  return code;
}

`

func (g *jsGen) emitRuntimeHelpers() string {
	var b strings.Builder
	b.WriteString(jsCore)
	if g.usesTry {
		b.WriteString(jsTry)
	}
	if g.usesTryWaiting {
		b.WriteString(jsTryWaiting)
	}
	if g.usesNum {
		b.WriteString(jsNum)
	}
	if g.usesActors {
		b.WriteString(jsActors)
	}
	if g.usesJsFfi {
		b.WriteString(jsFfi)
	}
	if slices.ContainsFunc(g.companions, func(c JSCompanion) bool { return c.Module.Package != symbol.StdPackage }) {
		b.WriteString(jsCompanionEvents)
	}
	switch {
	case g.testMode:
	case g.usesActors:
		b.WriteString(jsActorProgram)
	default:
		b.WriteString(jsProgram)
	}
	return b.String()
}
