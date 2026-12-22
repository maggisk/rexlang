# JS FFI: Companion Files for the Browser Target

## Problem

Rex compiles to JavaScript for the browser (`--compile --target=browser`), but
there's no way for user code or library authors to provide JavaScript
implementations for `external` declarations. Today:

- **Stdlib builtins** (String, Math, etc.) are hardcoded in
  `internal/codegen/javascript.go` — each one is hand-written inline JS.
- **Std:Js** uses `error "browser-only builtin"` stubs — the codegen intercepts
  calls by name and emits inline JS. Not extensible by users.
- **Per-function `.js` files** exist as a mechanism (`loadCompanionJS` in
  `resolve.go`) but are unused — no stdlib or user code ships `.js` companions.

The Go FFI solves this well: companion `.go` files sit alongside `.rex` files,
the compiler discovers them by convention, and `rex check` validates they
compile. We need the JS equivalent.

## Goals

1. **Same `external` keyword** — `external name : Type` works for both Go and JS
   targets. No new syntax.
2. **ESM output** — browser target emits ES modules. Modern browsers load them
   natively via `<script type="module">`. No bundler required for development.
3. **Optional bundler for prod** — users can point esbuild/Vite at the output
   for optimized production builds.
4. **Library support** — packages (tea-rex, rex-db) can ship JS companions
   alongside Go companions.
5. **No auto-conversion** — companions work with Rex's JS runtime
   representations directly. Generated helpers and constructors make this
   ergonomic.

---

## Output model

### ESM-only — no IIFE

The current `--target=browser` emits a single IIFE-wrapped `.js` file. This
changes to an **output directory** of ES modules:

```bash
rex --compile --target=browser src/Main.rex              # default: ./dist/
rex --compile --target=browser --out=public src/Main.rex  # custom output dir
```

Output directory:
```
dist/
  Main.mjs              # compiled Rex program (all Rex code)
  rex_prelude.mjs       # runtime helpers (list conversion, constructors)
  String.mjs            # stdlib companion (copied from embedded)
  Math.mjs              # stdlib companion
  Canvas.mjs            # user companion (copied from src/)
  index.html            # <script type="module" src="Main.mjs">
```

`Main.mjs` has real `import` statements pointing at companions:
```javascript
import { length, toUpper } from "./String.mjs";
import { drawCircle } from "./Canvas.mjs";

// ... compiled program ...

export function main() { return $main(null); }
```

### Development workflow

```bash
rex --compile --target=browser --out=public src/Main.rex
cd public && python3 -m http.server
# open http://localhost:8000 — browser resolves ESM imports natively
```

No bundler, no build step. Reload to see changes.

### Production workflow

```bash
rex --compile --target=browser --out=dist src/Main.rex
npx esbuild dist/Main.mjs --bundle --outfile=public/app.js
# or: npx vite build dist/
```

User brings their own bundler. Tree-shaking, minification, npm dependency
resolution all handled by the bundler.

### Why drop IIFE

The IIFE mode created a dual-mode problem: companion files needed to work
both as standalone scripts (IIFE inlining) and as ES modules (ESM imports).
This required fragile import stripping and special handling.

ESM-only eliminates this complexity. The cost — a directory instead of a single
file — is minimal. `<script type="module">` is supported in all modern browsers.
For users who need a single file (legacy browsers, embedding), a bundler
produces one.

---

## Companion file format

### Location & naming

Companion `.mjs` files live alongside `.rex` files, **one per module**:

```
# Stdlib (embedded in binary)
internal/stdlib/rexfiles/
  String.rex          # external length, toUpper, split, ...
  String.go           # Go companion (existing)
  String.mjs          # JS companion (new)
  Math.rex
  Math.go
  Math.mjs
  Http/
    Server.rex
    http.server.go    # Go companion (existing convention: lowercase dotted)
    Server.mjs        # JS companion: same name as .rex file

# User library
tea-rex/src/
  Html.rex
  Html.mjs            # JS companion

# User application
my-app/src/
  Canvas.rex          # external drawCircle, clearCanvas, ...
  Canvas.mjs          # JS companion
```

**Convention**: the companion file has the same basename as the `.rex` file,
with `.mjs` extension.

**Why `.mjs`?** Avoids collision with compilation output (which uses `.js` or
`.mjs` for the compiled entry point). Signals "ES module" — companions are
standard ES modules that can be tested with Node.js, imported by other JS code,
and resolved by any bundler.

### Contents

Companions are **standard ES modules** with named exports matching the
`external` declarations in the corresponding `.rex` file:

```javascript
// String.mjs — JS companion for Std:String

import { arrayToList, listToArray } from "./rex_prelude.mjs";

export function length(s) {
    return s.length;
}

export function toUpper(s) {
    return s.toUpperCase();
}

export function split(sep, s) {
    return arrayToList(s.split(sep));
}

export function join(sep, lst) {
    return listToArray(lst).join(sep);
}
```

**Named exports** — the compiler imports specific names (`import { length }
from "./String.mjs"`). Default exports are not used. JavaScript has several ways to write
one, and not all of them work with every `--module`: see [Output emission](#output-emission).

**Parameter order** matches the Rex type signature. If
`external split : String -> String -> List String`, the companion function
is `export function split(sep, s)` — first param is first arrow, second is
second.

**Currying is handled by the compiler**, not the companion. The companion
always receives all arguments uncurried. A call with all of them is a plain
call, and where the function is a value, the codegen wraps it in arrow functions:

```javascript
// Generated in Main.mjs
import { split as Std$String$split } from "./String.mjs";
Std$String$split(",", line)                        // split "," line
Std$List$map((a0) => Std$String$split(",", a0), x) // map (split ",") x
```

**Helper functions** in the companion that aren't `external` are private.
They're not exported and invisible to Rex.

### External imports

Companions can import anything — browser APIs, npm packages, other JS:

```javascript
// Markdown.mjs
import markdownIt from "markdown-it";
const md = markdownIt();

export function render(s) {
    return md.render(s);
}
```

In dev mode (native ESM), bare specifiers like `"markdown-it"` won't resolve
in the browser — the user needs an import map or a dev server like Vite that
rewrites imports. Companions that only use browser globals and the Rex prelude
work without any tooling.

---

## `rex_prelude.mjs` — Runtime helpers

The prelude provides constructors and conversion utilities for Rex's JS
runtime types. Generated by `rex check --target=browser` (see validation
section). Committed to the repo.

### Contents

```javascript
// rex_prelude.mjs — generated, do not edit

// -- Lists --

export function listToArray(lst) {
    const arr = [];
    while (lst !== null) {
        arr.push(lst.head);
        lst = lst.tail;
    }
    return arr;
}

export function arrayToList(arr) {
    let lst = null;
    for (let i = arr.length - 1; i >= 0; i--) {
        lst = { $tag: "Cons", head: arr[i], tail: lst };
    }
    return lst;
}

export function cons(head, tail) {
    return { $tag: "Cons", head, tail };
}

export const nil = null;

// -- Maybe --

export function just(val) {
    return { $tag: "Just", _0: val };
}

export const nothing = { $tag: "Nothing" };

// -- Result --

export function ok(val) {
    return { $tag: "Ok", _0: val };
}

export function err(msg) {
    return { $tag: "Err", _0: msg };
}

// -- Tuples --

export function tuple2(a, b) { return [a, b]; }
export function tuple3(a, b, c) { return [a, b, c]; }

// -- Unit --

export const unit = undefined;

// -- Failures --

export function fail(message) {
    throw Object.assign(new Error("error: " + message), { isRexFailure: true });
}

// -- Actor bridge --

export function send(pid, msg) {
    pid.send(msg);
}
```

### `fail` in the prelude

A companion function that cannot go on calls `fail("no such row")`. That is like `error` in Rex: it ends what is
running, and prints `error: no such row` without a stack trace. Anything else that a companion throws ends the same things, but
prints its stack trace too. [actors-spec.md](actors-spec.md) has the rules.

If something can go wrong that the caller may want to handle, return a `Result` instead.

### `send` in the prelude

The prelude exports `send` so that companions can push async results into the
actor system from Promise callbacks:

```javascript
// In a companion:
import { send, ok, err } from "./rex_prelude.mjs";

export function httpFetch(url, pid) {
    fetch(url)
        .then(r => r.text())
        .then(text => send(pid, ok(text)))
        .catch(e => send(pid, err(e.message)));
    return null; // unit
}
```

This enables async JS interop without async/await in Rex (see Async section).

---

## Generated `<Module>.types.mjs`

Like `*.types.go` for the Go FFI, the compiler generates JS constructor
functions for ADTs and records:

```javascript
// Html.types.mjs — generated, do not edit

// type Html = Text String | Element String (List Attribute) (List Html)
export function Text(a0) {
    return { $tag: "Text", _0: a0 };
}
export function Element(a0, a1, a2) {
    return { $tag: "Element", _0: a0, _1: a1, _2: a2 };
}

// type Attribute = Attr String String | Event String (JsRef -> Msg)
export function Attr(a0, a1) {
    return { $tag: "Attr", _0: a0, _1: a1 };
}
export function Event(a0, a1) {
    return { $tag: "Event", _0: a0, _1: a1 };
}
```

Companion usage:

```javascript
import { Text, Element, Attr } from "./Html.types.mjs";
import { arrayToList } from "./rex_prelude.mjs";

Element("div",
    arrayToList([Attr("class", "wrapper")]),
    arrayToList([Text("hello")]))
```

Generated by `rex check --target=browser`. Committed to the repo. Mirrors Go's
`*.types.go`, with the same lifecycle, but there is one for every module with types. Go's are only for modules with a companion file.

Only modules with `type` declarations produce output. Pure external modules
(no type declarations) produce no `.types.mjs`.

---

## Async without async/await

Rex has no async/await keywords. An actor waits with `receive`, and a companion sends it a message when something
is done. [actors-spec.md](actors-spec.md) has the rules for actors.

### How it works

```rex
external httpFetch : String -> Pid (Result String String) -> ()

-- Rex code: an actor that waits for the page
load url appPid =
    spawn \me ->
        let
            _ = httpFetch url me
            result = receive me
        in send appPid result
```

1. The actor calls `httpFetch(url, me)`, which starts the fetch and returns.
2. `receive me` waits. The other actors go on, and once all of them wait, the browser gets its turn.
3. `fetch` resolves and calls `send(pid, ok(text))`.
4. `send` puts the message into the mailbox and runs the actors until everybody waits again. Then it returns.

So an event has had its whole effect when its handler returns: a click has changed the page. If that takes long
(50 ms), the page gets a turn, and the rest comes after it.

### Functions of Rex in a companion

A function that a companion gets takes one argument and returns the result, or the function for the next argument:
`f(1)(2)`. An external itself gets all its arguments at once.

Whatever calls it, such a function is **no actor**, not even if an actor has called the companion. So `receive` fails
in it. `send`, `spawn`, `monitor`, `call` and `tryCall` work, but JavaScript has one stack: the function has to return before anything else can
happen. A `call` in it runs the other actors until the answer is there. If they all wait and it is not, because it
needs a timer, an event or something that is being loaded, or if it is not there after 5 seconds, it fails:

```
error: call cannot wait here, because JavaScript called this code and has to go on first
```

Start an actor for that, as above.

A failure in such a function is an exception, which goes through the companion to the code of the program that has called it. If nobody has, because an event has called
the function, the page prints its line with `in an event handler: ` in front, and goes on. Callbacks of `Std:Js` (`jsCallback`) do the same: what
fails while `jsCall` runs goes through it, and does not become an `Err`.

### What the compiler does

JavaScript cannot stop in the middle of a function, unless that is a generator. So a function that may wait for a message becomes
one, and a small scheduler runs it (`internal/codegen/jsruntime/actors.mjs`). All others stay plain functions. `ir.Waiting` finds out which may wait,
from the types: it follows functions through arguments, fields, lists and messages. A function value that
may wait is a plain function with a property `$gen`, which the code of the program uses. Companions do not need to know: they call the function.

A companion function itself never waits for a message of Rex. An `external` with the type `Pid a -> a` returns at once, or blocks the page.

### TEA integration (tea-rex)

In tea-rex, `update` returns a command, which is a function that gets `dispatch`:

```rex
update : Msg -> Model -> (Model, Cmd Msg)

Cmd (\dispatch -> httpFetch request (\result -> dispatch (GotResponse result)))
```

`dispatch` sends a message to the actor of the app, so it can be called at any time. A command that waits for something starts an actor.

---

## Compiler integration

### Discovery

When compiling with `--target=browser`, the import resolver looks for
companion `.mjs` files:

```
Module "Std:String"    → internal/stdlib/rexfiles/String.mjs (embedded)
Module "tearex:Html"   → <package-src>/Html.mjs
User module "Canvas"   → <src-root>/Canvas.mjs
```

**Target overlays**: `Foo.browser.rex` is merged with `Foo.rex` before
companion lookup. The companion implements the merged set of externals.
Target-only modules (e.g., `Js.browser.rex` with no base `Js.rex`) work the
same way — the companion is `Js.mjs`.

### Unresolved externals

If no companion exists, behavior depends on the builtin:

1. **Codegen-handled builtins** (Std:Js, actor runtime, core runtime): no
   companion needed, codegen emits inline JS as today.
2. **Stdlib builtins with companions**: companion provides the implementation.
3. **Unresolved externals**: a compile error if the program can reach one, see
   [Error messages](#error-messages). Importing the module is fine. A test that can reach one is
   skipped, and says so.

### Output emission

1. Compile all Rex code into `Main.mjs` (all modules inlined, as today).
2. For each module of which the program uses externals from a companion:
   - Copy the companion `.mjs` to the output directory. If two modules have
     companions of the same name, as `Foo.Util` and `Bar.Util` do, the second one
     goes to a folder of its own: `pkg.Bar.Util/Util.mjs`.
   - Generate `rex_prelude.mjs` next to it, and `Module.types.mjs` if it imports
     that.
   - Emit an `import` of the functions that are used at the top of `Main.mjs`.
     They get names of their own there, so companions can export the same names.
3. Generate `index.html` with `<script type="module" src="Main.mjs">`.

With `--module=cjs` or `--module=global` everything is in one file, also the
companions. Those can then only import the two generated files, with
`import { a, b as c } from` or `import * as Name from`, and have to export each
function where it is defined.

| A companion exports with | `--module=esm`, the default | `--module=cjs`, `--module=global` |
|---|---|---|
| `export function a`, `export const a = 1, b = 2`, at the start of a line | yes | yes |
| `export { a }`, `export { a as b }`, `export let`, `export async function`, `export class`, `export default` and the rest, and the first row after a blank or another statement | yes | a compile error |

`rex check --target=browser` accepts all of them, because it checks for `--module=esm`. So a library that should work with
every `--module` uses only those in the first row.

The file is called `Main.mjs` with every `--module`, and its content differs:

| | Content | How it is used |
|---|---|---|
| `esm` | an ES module, which also exports `main` | as it is: `<script type="module" src="Main.mjs">`, or `import` |
| `cjs` | CommonJS: `module.exports = { main }` | Rename it to `Main.cjs`, then `require("./Main.cjs").main()`. Node.js takes every `.mjs` for an ES module. As `Main.js` it works in a folder with a `package.json` that says `"type": "commonjs"` |
| `global` | a script that makes one global variable, `Rex` | In a plain `<script>`, where other scripts can call `Rex.main()` to run it again |
| `global:Name` | the same with a name of your own | `Name` can be any name for a variable in JavaScript, so it has no dots. Do not take one that a page already has, such as `Map` |

With `cjs` and `global`, nothing uses the copies of the companions, and `index.html` does not work for `cjs`.

A program starts by itself when it is loaded, except with `--module=cjs`. There its `main()` starts it, and returns the exit
code, or `undefined` if `main` still waits for an actor. In Node.js the process ends when `main` of Rex returns, with that exit
code, unless somebody else has called it (`cjs`) or there is a `document`, as in a test with a fake page.

---

## Stdlib migration

### Currently hardcoded builtins

The JS codegen currently inlines ~40 stdlib builtins as hand-written JS in
`emitRuntimeHelpers()` and `emitApp()`. These move to companion `.mjs` files:

| Module | Current | After |
|--------|---------|-------|
| `Std:String` | Hardcoded in codegen | `String.mjs` companion |
| `Std:Math` | Hardcoded in codegen | `Math.mjs` companion |
| `Std:IO` | Hardcoded (print only) | Stays there. A browser has no files and no `readLine` |
| `Std:Json` | Hardcoded in codegen | `Json.mjs` companion |

### What stays in codegen

**Std:Js** — the JS FFI primitives emit fundamentally different JS patterns
(property access, method calls, constructor invocation). These are codegen
transforms, not function calls.

**Actor runtime** — the functions of `Std:Process` work together with the code that the compiler
makes of what may wait for a message (see "Async without async/await"). `try` of `Std:Result` is there too, because
its argument may wait.

**Core runtime** — `$not`, `$showFloat`, `$error` and the like are internal runtime
functions, not external builtins. None of them compares or shows values of any type: that
is done by the impls of `Eq`, `Ord` and `Show`, which externals do not get.

### Migration path

1. Implement companion loading and ESM output.
2. Move stdlib builtins to `.mjs` companions one module at a time.
3. Remove hardcoded builtin emission from codegen.

Each phase is independently shippable. Phase 1 unblocks user/library FFI.

---

## Validation: `rex check --target=browser`

Extend `rex check` to validate JS companions:

```bash
rex check                   # validate Go companions (existing)
rex check --target=browser  # validate JS companions (new)
```

### What it does

1. Parse all `.rex` files, collect `external` declarations per module.
2. For each module with externals, look for `<Module>.mjs`, and check that it exports
   each of them, in any of the ways that JavaScript has.
3. List those that only have a Go version: `Only for the native target: Db.open`. That is
   no error, because a library can have externals for one target. An external that
   neither file has is one.
4. Generate `rex_prelude.mjs` in `src/` (committed, for dev-time imports).
5. Generate `<Module>.types.mjs` for each module with type declarations.

`rex check` without a target does the same the other way round: it lists the externals that only a
`.mjs` file has.

### What it does NOT do

Full validation (running the JS, type checking) is left to the user's test
suite. This matches Go FFI where `rex check` runs `go build` but doesn't
execute. JS has no static compilation step to leverage.

---

## Package/library support

### Library structure

A Rex library targeting both Go and browser ships both companion types:

```
tea-rex/
  rex.toml              # [package] name = "tearex"
  src/
    Html.rex             # type Html, external renderToDOM, ...
    Html.go              # Go companion
    Html.mjs             # JS companion
    Html.types.go        # Generated by rex check
    Html.types.mjs       # Generated by rex check --target=browser
    rex_runtime.go       # Generated by rex check
    rex_prelude.mjs      # Generated by rex check --target=browser
  go.mod                 # Generated by rex check
```

### Consuming libraries

When an app imports a package with JS companions:

```toml
# my-app/rex.toml
[dependencies]
tearex = { path = "../tea-rex" }
```

The compiler follows the same path as Go companions:
1. Resolve package source root from `rex.toml`.
2. For each module with externals, look for `<Module>.mjs` in the package.
3. Copy companion to output directory, emit import in `Main.mjs`.

---

## Type representation reference

Companions receive and return Rex values in their JS representation:

| Rex type | JS representation | Example |
|----------|-------------------|---------|
| `Int` | `number` (integer) | `42` |
| `Float` | `number` (float) | `3.14` |
| `String` | `string` | `"hello"` |
| `Bool` | `boolean` | `true` |
| `()` | `undefined` | `undefined` |
| `List a` | cons cells / `null` | `{$tag:"Cons", head:1, tail:null}` |
| `(a, b)` | array | `[1, "two"]` |
| `(a, b, c)` | array | `[1, 2, 3]` |
| `Maybe a` | tagged object | `{$tag:"Just", _0:42}` |
| `Result a b` | tagged object | `{$tag:"Ok", _0:val}` |
| Record | plain object | `{x:10, y:20}` |
| ADT | tagged object | `{$tag:"Circle", _0:5}` |
| `a -> b` | function | `(a) => b` |
| `JsRef` | raw JS value | anything |

**An `Int` can be `-0`**, for instance as the result of `0 * -3`. Rex code cannot
tell, but a `Float` can. So a companion that returns an `Int` as a `Float` has to
return `n + 0`.

**A `String` is a list of code points** in Rex, and a JavaScript string one of UTF-16 units. So a companion that counts, cuts or sorts
strings has to take care of what is above U+FFFF: `[..."😀"].length` is 1. Half a surrogate pair is no text for Rex, so do not
return one.

**An `Int` is exact up to ±2^53.**

**ADT field numbering**: constructor arguments are `_0`, `_1`, `_2`, etc.
Zero-argument constructors have no `_N` fields. A compiled program has one object for
all `Nothing`, and a companion can make its own. So compare `$tag`, never two objects
with `===`, and do not change a value that came from Rex.

**List cells have a `tail`.** That is how they differ from the values of a
program's own type with a constructor called `Cons`. `cons` and `arrayToList` from
`rex_prelude.mjs` make them.

**`()` is `undefined`**, and `[]` is `null`. So a function with the result `()` does
not have to return anything. What it does return is ignored, also `null`. Inside
of another value, as in `Ok ()`, write `unit`.

**Values do not say which type they have.** Trait impls are chosen from types when
a program is compiled, so nothing looks for it. Companions written before 2026-12
may still add a `$type` field: it is ignored.

---

## Error messages

### An external that the target does not have

It is an error if the program can reach it. The error stands at the last place in the
user's own code on the way there, also if a package uses it. `rex build` says the same about an external
that only has a JavaScript version.

```
-- NOT AVAILABLE ── src/Main.rex

Canvas.draw is not available on the browser target. The program gets there like this: main →
picture → Canvas.draw. Leave it out here, or put what differs into a file for each target:
Main.native.rex and Main.browser.rex.

It is an external, and there is no file src/Canvas.mjs that has it for this target. If it can exist
there, write it:

export function draw(a1, a2) {
    throw new Error("draw is not written yet");
}

     4|     draw n "x"
```

In `rex --test --target=browser`, tests that can reach one do not run and count as skipped:

```
SKIP: draws a picture — Canvas.draw is not available on the browser target
```

`rex check` looks at a whole library instead, and lists the externals that only the other target has.

---

## Examples

### Simple companion (browser APIs only)

```rex
-- Canvas.rex
import Std:Result (Ok, Err)
import Std:Js (JsRef)

external getContext2d : JsRef -> Result JsRef String
external fillRect : Int -> Int -> Int -> Int -> JsRef -> ()
external setFillStyle : String -> JsRef -> ()
```

```javascript
// Canvas.mjs
import { ok, err } from "./rex_prelude.mjs";

export function getContext2d(canvas) {
    try {
        const ctx = canvas.getContext("2d");
        if (!ctx) return err("getContext returned null");
        return ok(ctx);
    } catch (e) {
        return err(e.message);
    }
}

export function fillRect(x, y, w, h, ctx) {
    ctx.fillRect(x, y, w, h);
    return null;
}

export function setFillStyle(color, ctx) {
    ctx.fillStyle = color;
    return null;
}
```

### Async companion (fetch via actor bridge)

```rex
-- Http.rex
import Std:Result (Ok, Err)
import Std:Process (Pid)

external httpFetch : String -> Pid (Result String String) -> ()
```

```javascript
// Http.mjs
import { send, ok, err } from "./rex_prelude.mjs";

export function httpFetch(url, pid) {
    fetch(url)
        .then(r => r.text())
        .then(text => send(pid, ok(text)))
        .catch(e => send(pid, err(e.message)));
    return null;
}
```

Rex usage:
```rex
import Http (httpFetch)
import Std:Process (spawn, receive, send)

fetchFor url appPid =
    spawn \me ->
        let
            _ = httpFetch url me
            result = receive me
        in send appPid result
```

### Companion with npm dependency

```rex
-- Markdown.rex
external render : String -> String
```

```javascript
// Markdown.mjs
import markdownIt from "markdown-it";
const md = markdownIt();

export function render(s) {
    return md.render(s);
}
```

Requires a bundler or import map to resolve `"markdown-it"`.

### Library companion (tea-rex)

```rex
-- Html.rex (in tea-rex)
external mountApp : String -> (JsRef -> ()) -> ()
```

```javascript
// Html.mjs (in tea-rex)
import { listToArray } from "./rex_prelude.mjs";
import { Text, Element, Attr } from "./Html.types.mjs";

export function mountApp(selector, renderCallback) {
    const root = document.querySelector(selector);
    renderCallback(root);
    return null;
}

// Internal helper — not exported to Rex
function vdomToNode(vdom) {
    if (vdom.$tag === "Text") {
        return document.createTextNode(vdom._0);
    }
    const el = document.createElement(vdom._0);
    for (const attr of listToArray(vdom._1)) {
        if (attr.$tag === "Attr") {
            el.setAttribute(attr._0, attr._1);
        }
    }
    for (const child of listToArray(vdom._2)) {
        el.appendChild(vdomToNode(child));
    }
    return el;
}
```

---

## Decisions

- **ESM-only output.** Drop IIFE. Browsers support `<script type="module">`
  natively. Eliminates dual-mode complexity. Bundler optional for prod.

- **Output is a directory.** `--out` flag specifies location (default `./dist/`).
  Contains `Main.mjs`, companions, prelude, and `index.html`.

- **Companions use `export`.** Standard ES modules. Testable with Node.js.
  Importable by other JS code. Resolvable by any bundler.

- **One `.mjs` per module** (not per function). Mirrors Go FFI. Replaces the
  current unused per-function `.js` mechanism.

- **No auto-conversion.** Companions receive and return Rex's JS runtime
  representations directly. `rex_prelude.mjs` and `*.types.mjs` provide
  ergonomic helpers.

- **Generated `.types.mjs`.** Constructor functions for ADTs and records,
  like Go's `*.types.go`. Generated by `rex check --target=browser`.
  Committed to repo.

- **`rex_prelude.mjs` generated and committed.** Contains list conversion,
  Maybe/Result constructors, `fail`, and `send` for the actor bridge. Generated by
  `rex check --target=browser`, committed for dev-time imports.

- **Std:Js stays intercepted in codegen.** The JS FFI primitives are codegen
  transforms, not function implementations. Same for the actor runtime.

- **Currying handled by compiler.** Companions are always uncurried — they
  receive all arguments. Where one is used as a value, the codegen wraps it in
  functions with one parameter each, based on the `external` type signature.

- **Async via actors, not language keywords.** No async/await in Rex.
  Companions use Promises and call `send` to push results into the actor
  system.

- **`main` has no pid.** It can `call` actors and wait for the answer, but it has no mailbox, so `receive` fails in it.
  That is the same natively.

---

## Open questions

1. **Stdlib companion embedding.** Stdlib `.go` companions are embedded via
   `//go:embed` in `internal/stdlib/embed.go`. Stdlib `.mjs` companions need
   the same treatment. The embed directives need to include `*.mjs` files.

2. **Pre-bundled companions.** Should we support a `Canvas.bundled.mjs`
   convention where the user pre-bundles their companion (resolving npm
   imports)? The compiler would prefer the bundled version. This lets users
   with npm deps avoid a full project bundler setup.

3. **Validation depth.** Go FFI runs `go build`. JS has no equivalent static
   check. Is verifying that export names exist sufficient, or should we run
   a JS parser for deeper validation?

4. **Tree-shaking companions.** If only one function from a companion is used,
   the entire file is still copied to the output. JS bundlers handle dead code
   elimination well, but in unbundled dev mode there's no tree-shaking.
   Acceptable?
