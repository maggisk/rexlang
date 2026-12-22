# Rex revival plan

Status, 2026-12-22: steps 0–4 (approved 2026-12-12) are **done**, in more than 250
local commits on the `revival` branch here and 2 in tea-rex. Nothing is pushed or
merged, so CI has not run yet. Steps 5–7 need more discussion and their own specs
first.

Of the appendix, only `rex fmt` on a `"""` string is left (step 7, in
`conformance/known_failures.txt`). Large integers in JS lose precision on purpose, which
the README says. Sections 1 and 2 and the appendix describe the state before step 0.

Based on reading the compiler, stdlib, tea-rex, rex-website, rex-db and
diamond-viewer, and on about 90 small probe programs run through both the Go
and JS backends. Every defect in the appendix was reproduced, unless its row
says otherwise.

## 1. Where things stand

**Healthy.** Lexer, parser, HM inference core, pattern matching, records, the
IR shape, and most stdlib APIs. All 228 Go tests, all examples and all stdlib
tests pass. The website server, its browser bundle, the diamond-viewer server
and the rex-db demo all compile. The rex-db demo also runs correctly.

**Not healthy.** The tests pass because they avoid the broken areas:

- `make test` runs only 46 of the 228 Go tests. The `-run 'TestGo'` filter in
  `scripts/test-all.sh:27` applies to every package. No JS backend test runs.
  There is no CI.
- Stdlib tests run each module as the main file, never as an import.
  `Std:DateTime` passes its tests but does not compile in Go when imported.
- Nothing compares the two backends. `Std:Map` crashes on first insert in JS.

**Most serious findings**

| | |
|---|---|
| Security | tea-rex `Static` routes serve files outside their directory. `/static/%2e%2e/...` gets past Go's path cleaning. The website keeps `kanban.db` one level above `static/`. |
| Servers degrade | A looping actor slows down with every message: 5k messages take 1.9s, 10k take 6.5s, 20k take 24s. Cause: no tail-call optimization, plus a stack walk on every `receive`. The docs say tail calls are optimized. They are not. |
| Types can lie | `f : a -> b` with `f x = x` is accepted, so `1 + f "boom"` crashes at runtime. This breaks the "no runtime errors" goal. |
| Float code is blocked | `add : Float -> Float -> Float` with `add a b = a + b` is a type error. Operands default to `Int` before the annotation is considered. |
| Wrong program runs | Two `rex` commands in one directory share a build folder. In my test both printed the first program's output. |

## 2. Root causes

The 52 defects in the appendix mostly reduce to four causes.

**A. Names are strings, resolved twice.** The typechecker loads modules one way
(`CheckModule`). `internal/ir/resolve.go` then re-parses everything and renames
by text, ignoring scope. The two disagree. That gives import-order failures,
broken multi-module packages, imports clobbering local variables, and impls
that cannot call helper functions. Types are identified by bare name, so two
pages that each define `Model` cannot be used together.

**B. Types are thrown away before code generation.** The checker knows every
type, but the IR does not receive them. Both backends guess: by field name, by
local function name, or by inspecting values at runtime. That gives JS float
division that truncates, `-x` crashing on Floats, `show 2.0` differing between
targets, and all-`any` Go code that is about 6x slower than plain Go on
`fib 40`.

**C. The checker has gaps.** Annotations are compared after inference instead of
guiding it. Unknown types, unbound type variables and partial record patterns
are accepted.

**D. Two hand-written backends with no shared test suite.** They drift.

## 3. Approaches considered

1. **Patch the defects one by one.** Cheapest start. But A and B would keep
   producing new defects, and type-driven JSON decoding stays impossible.
2. **Rebuild the middle, keep both ends (recommended).** Keep the lexer, parser,
   inference core, stdlib and emitters. Replace module loading, name resolution
   and trait dispatch with one front end that outputs a *typed* program.
3. **Start over, or drop a backend.** Dropping JS kills tea-rex. Dropping Go
   kills the server half and the interop story. Too much works to restart.

## 4. The plan

Sizes are relative: S, M, L. Each step ends with everything green and is useful
on its own.

### Step 0 — Safety net (S)

1. Fix `scripts/test-all.sh` so all 228 tests run. Add CI.
2. Add `rex --test --target=browser`, running compiled tests under Node.
3. Add a `conformance/` suite: small programs with expected output, run on both
   backends. Load the appendix in as known failures, so progress is countable.
4. Add a test that imports every stdlib module and touches every export.
5. Fix the path traversal in tea-rex `Router.rex` now.
6. Build on `feature/auto-encode-decode` (2 commits ahead of master, tests
   pass): the `revival` branch starts from it.
7. Remove false claims from the docs: tail calls, the deleted WasmGC backend,
   unbounded mailboxes.
8. List which stashes, dead worktrees and old branches look safe to prune. Do
   not delete any. `http-client` is worth keeping; diamond-viewer already
   imports it.

**Done when** one command tests both backends and CI fails on anything new.

### Step 1 — Make the type checker trustworthy (M)

This code survives the rebuild, so fixing it first is not wasted work.

1. Check bodies *against* their annotation. This fixes the soundness hole, Float
   arithmetic, and `u.name` being "ambiguous" when two records share a field.
2. Delay the default-to-`Int` rule until nothing else decides the type.
3. Reject unknown types, wrong type-argument counts and unbound type variables.
4. Look inside record patterns when checking exhaustiveness. Warn on
   unreachable arms.
5. Order top-level bindings by proper dependency groups. Today one recursive
   pair makes everything downstream lose its polymorphism, and annotations in
   the group are ignored.
6. Fix parsing of traits with more than one method.
7. Remove the quadratic environment copying: 3k lines check in 0.5s, 6k in 2.1s,
   12k in 7.7s.

**Done when** no probe typechecks and then fails on a type at runtime.

### Step 2 — One front end with typed output (L)

The refactor everything else depends on.

1. One module loader. Each file is parsed once and identified by package + path.
2. Scope-aware name resolution. Values, types and constructors get unique
   identities.
3. This brings `import Pages.A (Msg)`, `A.Msg` in types, and `when A.Click n ->`
   in patterns. All three fail today.
4. The checker outputs a typed program: every node knows its type, and every
   trait call knows its impl.
5. Delete `internal/ir/resolve.go`, the global caches and the name guessing.
6. One pipeline function for run, test, build, `--types`, `--graph`, `check` and
   the LSP. `cmd/rex/main.go` currently repeats it.
7. Separate build folders per program, and deterministic output.

**Done when** the module defects pass and `resolve.go` is gone.

### Step 3 — Backends on the typed program (L)

1. Resolve trait calls from types (see section 6). Make `==` and `<` respect
   `Eq` and `Ord`. Today `(1, 2) < (2, 3)` is silently `false`.
2. Go: real `int64`/`float64`/`string`/`bool` where known, direct calls instead
   of closure chains, no build errors from unused variables.
3. Both: tail calls become loops. Today `List.range 0 20000` overflows in JS.
4. JS: correct numeric behaviour, and the missing stdlib pieces (`sort`,
   `Bitwise`, `Random`, `Result.try`). Anything unavailable on a target becomes
   a compile error instead of a `ReferenceError`.
5. Actors: give each actor its real pid (it is `nil` in Go today, so
   `send me ...` crashes), growable mailboxes, a defined result when calling a
   dead actor, and `receive` that works anywhere in JS.

**Done when** the conformance suite is identical on Go and JS.

### Step 4 — Finish auto-derive (M)

Phases 3–7 of `derive-spec.md`, plus `Ord`. Step 3 makes this simpler: no
runtime `$type` tags on JS records, and no hand-passed element decoders.

One change to the spec: types whose constructors all have no payload encode as
plain strings (`"Todo"`, not `{"$tag": "Todo"}`). That matches how the website
already stores columns in SQLite and JSON.

### Step 5 — Language features the libraries need (M)

See section 5. Each gets its own short spec.

### Step 6 — Rebuild the libraries on top (M–L)

1. **tea-rex:** move DOM calls to a JS companion file (supported since April but
   unused). Test the 589-line browser runtime, which has no tests. Add keyed
   children, typed HTTP, path parameters and a request body limit.
2. **rex-db:** typed rows, transactions, a declared `Connection` type.
3. **rex-website:** delete the hand-written codecs. Ship it.
4. **diamond-viewer:** finish the client, which does not compile today.

### Step 7 — Tooling and launch (M)

1. Errors: exact spans, several per run, correct lines inside `"${...}"`, and
   the file name for errors in imported modules.
2. LSP: load packages (today it reports an error on every project import), then
   hover and go-to-definition. Step 2 provides the data.
3. `rex fmt` on the syntax tree. The current one rewrites text inside `"""`
   strings.
4. One command style: `rex test`, `rex build --target=browser`, `rex types`.
5. README, docs, `go install`, rexlang.dev.

## 5. What the libraries ask of the language

Counted over about 3,000 lines in the sibling projects.

| Feature | Evidence | Step |
|---|---|---|
| **Typed encode/decode** for JSON and DB rows | 109 lines of hand-written codecs across three files | 4 |
| **`<-` in let-blocks** for `Result`/`Maybe` | 28 `when Err` arms, some only passing the error on | 5 |
| **Effect lines without `_ =`** | 113 lines that bind a result to `_` | 5 |
| **Patterns in lambdas and parameters** | `\pair -> match pair when (p, v) -> ...` | 5 |
| **Platform contracts** | `.native` and `.browser` files are never checked against each other; `rex check` skips them | 5 |
| **Type imports, qualified constructors** | `App.rex` and `Kanban.rex` both define `Msg` and `Model` | 2 |
| **Float-friendly arithmetic** | `sum` and `product` only accept `[Int]` | 1, 3 |
| **Browser tests** | 0 tests for the DOM diffing code | 0 |

What that looks like, using code from the website:

```rex
-- today
initDb path =
    match open path
        when Err e ->
            Err e
        when Ok conn ->
            match exec "CREATE TABLE ..." [] conn
                when Err e ->
                    Err e
                when Ok _ ->
                    Ok conn

-- with <-
initDb path =
    let
        conn <- open path
        _ <- exec "CREATE TABLE ..." [] conn
    in Ok conn
```

```rex
-- today: 31 lines of getTextField / getIntField / rowToCard, then
rows |> map rowToCard

-- with typed decoding
loadCards : Connection -> Result [Card] DbError
loadCards conn =
    Db.query "SELECT id, title, col FROM cards" [] conn
```

```rex
-- platform contract: Html.rex declares it, both targets must implement it
platform browserMount : String -> model -> ... -> ()
```

**Not proposed:** pattern guards (you ruled them out), row polymorphism,
higher-kinded types, macros, reviving WasmGC.

## 6. Decisions

### Decided by the owner, 2026-12-12

1. **Trait impls are chosen from types, at compile time.** The compiler passes
   the right impl along invisibly. Decoding can follow from the expected type,
   so `Http.post "/api/kanban" cards Saved` can work. `Card:decoder` stays as
   the explicit form. Traits stay single-parameter, with no superclasses. This
   supersedes the runtime-dispatch parts of `derive-spec.md`.
2. **A signature must state its constraints.** `f : [a] -> [a]` that calls
   `sort` is an error, and the message suggests `f : Ord a => [a] -> [a]`.
   Signatures in the stdlib and sibling projects get updated.
3. **Numbers are polymorphic through `Num`.** `double x = x + x` is inferred as
   `Num a => a -> a`. Only `Int` and `Float` are `Num`, and users cannot add
   instances. An integer literal is always `Int`. A leftover `Num` variable with
   nothing else to decide it defaults to `Int`.
4. **Types whose constructors all carry no data encode as plain strings**
   (`"Todo"`). Accepted catch: giving such a type a constructor with data
   changes its stored format.
5. **Commits are local only**, on `revival` branches in rexlang and tea-rex.
   Nothing is pushed or merged to master/main, and no stash or old branch is
   deleted, without asking.

### Calls I made (say so if you disagree)

- Correctness comes before features. Features built on today's middle layer
  would have to be rebuilt.
- WasmGC is dropped from the docs and roadmap. Its code is already gone.
- `Int` in JS stays a plain number, exact to ±2^53, and this gets documented.
  BigInt would be exact but slow.
- `call` to an actor that has died crashes the caller with a clear message
  instead of hanging. A `Result`-returning variant is added alongside it.
- Integer division and modulo by zero fail the same way on both targets.
- `==` and `<` switch to `Eq` and `Ord` in the same step that derives those
  impls, so records and ADTs never lose `==` in between.
- Derived `show` follows today's style: strings are not quoted. Records print as
  `Card { id = 1, title = x }`.
- Each step gets its own detailed implementation plan when we reach it.

### Open questions for the owner

- **Should a type with an `Eq` of its own still get a derived `Ord`?** Today it does, and the two can disagree: `==` can say that two
  values are equal while `compare` puts one before the other. Then a `Std:Map` has both as keys, and sorting does not bring
  equal values together. It is also why `List.unique` asks for `Eq` only and compares each element with all others (O(n²)): a
  version with `Ord` would silently keep elements that `==` calls equal. If such a type had no `Ord` until somebody writes one,
  `unique` could ask for it and take time with n log n.
- **Should `DateTime.parse` reject dates that do not exist?** Today 2023-02-29 becomes March 1, month 13 becomes January of the
  next year, and numbers can have a sign. The proposal is an error for all of these. It changes what the library accepts.

For the talk about step 5, points of the language that came up (what to write today is in the README, "Where the grammar needs help"):

- `\u` escapes in strings, and literals such as `1e21`. Neither exists.
- Signatures for local definitions.
- `(f x).field`.
- `h :: t` and negative numbers in patterns.
- Record patterns directly after a constructor: `when Just Task { done = true } ->`.
- `let R { x = p } = r` without parentheses.

For step 6:

- If a response has two `Set-Cookie` headers, `Std:Http.Server` sends only the last one.

For step 7:

- `rex fmt` changes the text inside `"""` strings.
- The language server's answer to `shutdown` has neither `result` nor `error`, which the protocol asks for.

Deferred, because nothing goes wrong in ordinary programs:

- Compile time: types that double with each `let` (24 of them take 2.7 s), and 2,000 `else if` in a row (0.5 s).
- Compile time for JavaScript: `looper.joined` is cubic, which could only show with hundreds of functions in one `let rec`. Not measured.
- Size of the generated JavaScript: nested local functions, and `compare` for records with hundreds of fields.
- Speed: some loops box a value in each turn in Go.
- Two kinds of programs that are rejected, with an error that explains it: a constant that lists itself, as in a registry, and a
  `show` that calls itself after `readLine`.
- `rex check` accepts a Go companion that returns `(value, error)`; one that uses `Rex_Result_Ok` was never tried to the end.
- `rex check --target=browser` can misread rare ways to export something from JavaScript.
- A killed `rex install` can leave a folder `.installing-*`, which nothing reads.
- Windows: not tested. Old builds are probably never removed there.
- Tests that are missing or weak: the type parameters of an impl in `core.Specialize`, the order of external constants, and `indexOf`,
  where the random test finds a mistake with few seeds only.

## Appendix: reproduced defects

### Checker and parser (Step 1)

| Repro | Result | Where |
|---|---|---|
| `f : a -> b` / `f x = x` | accepted; casts anything to anything | `typechecker.go:2393` |
| `add : Float -> Float -> Float` / `add a b = a + b` | type error, inferred as Int | `typechecker.go:1159` |
| `u.name` with `u` annotated, two records have `name` | "ambiguous field" | `typechecker.go:933` |
| `match p when P { active = true } -> 1` | accepted; crashes at runtime | `typechecker.go:1363`, `1425` |
| `type Box = Box a` | accepted; String readable as Int | no check in `TypeDecl` |
| `f : Intt -> Nope` | accepted | `typechecker.go:1831` |
| `-"abc"` | accepted; Go build error, `NaN` in JS | `typechecker.go:686` |
| `f == f` on functions | accepted; `false` in Go, `true` in JS | `inferBinop` |
| Trait with two methods, first ending in a type name | parse error | `parser.go:1673` |
| Polymorphic function that uses a mutually recursive pair | false type error | `typechecker.go:3295` |
| Wrong annotation on a mutually recursive function | ignored | `typechecker.go:3295` |
| Arm after `when _ ->` | no warning | `checkExhaustive` |
| Using a module's record type without importing it | accepted | `mergeRecordFields` |

### Names and modules (Step 2)

| Repro | Result | Where |
|---|---|---|
| `import Std:String as S` then `import Std:List as L`, use `L.map` | Go build error, JS ReferenceError; works in the other order | `resolve.go:137` |
| `import Std:IO (println)` plus `import Std:IO as IO` | same | `resolve.go:137` |
| `import Std:List (length)` then `f length = length + 1` | local variable replaced by the import | `resolve.go:318` |
| `impl` body that calls a helper function | undefined at build; breaks `Std:DateTime` in Go | `resolve.go:274`, `shake.go` |
| Package module importing its own sibling | undefined in the consuming app | `resolve.go:164` |
| App and package both have an `Html` module | wrong module used | `typechecker.go:2572` |
| Two modules that each define `Model` | false "no field" error | types keyed by bare name |
| `import Pages.A (Msg)`, or `when A.Click n ->` | not exported / parse error | parser, `CheckModule` |
| `let (a, b) = (1, 2)` at top level | silently dropped, then undefined | `lower.go:97` |
| Top-level binding named `error` | Go build error | `golang.go` naming |
| Importing List's `length` in a module that also uses String | Go build error (seen testing `Kanban.rex`) | `golang.go:554` |
| Two `rex` runs in one directory | wrong program runs | `main.go:1225` |
| Same source built repeatedly | differing Go output | `golang.go:681` |

### Backends and runtime (Step 3)

| Repro | Result | Where |
|---|---|---|
| Any unused `let` variable | Go build error | `golang.go:1123` |
| `neg x = -x` on a Float | Go crash | untyped IR |
| `fdiv a b = a * 1.0 / b`, `fdiv 7.0 2.0` | `3` in JS, `3.5` in Go | `javascript.go:1656` |
| `show 2.0` | `2.0` in Go, `2` in JS | `javascript.go:648` |
| `show [true]`, `show [1.0]` | crash in JS | `javascript.go:29` |
| `compare`, `eq`, `Std:Map` | crash in JS; second argument dropped | `javascript.go:1033` |
| Trait method whose first argument is not the trait type | "no instance" at runtime | runtime dispatch |
| `(1, 2) < (2, 3)`, `[1] < [2]` | `false` | `runtime.go:65` |
| `==` with a custom `Eq` impl | impl ignored | `inferBinop` |
| Counting loop | Go stack overflow at 50M; JS below 100k | no tail calls |
| `List.range 0 20000` | stack overflow in JS | no tail calls |
| 5-element tuple | Go build error | `runtime.go:32` |
| `"${record}"`, `"${(1, 2, 3, 4)}"` | prints `P` / `{1 2 3 4}` in Go | `rex_display` |
| `List.sort`, `Bitwise`, `Random`, `Result.try`, `Env` in JS | ReferenceError | missing `.mjs` files |
| Large integers in JS | lose precision silently | JS numbers |
| `send me msg` inside an actor | Go crash; pid is nil | `runtime.go:279` |
| Long-lived actor loop | each message slower than the last | `runtime.go:242` |
| 1025th unread message | sender blocks; docs say unbounded | `runtime.go:268` |
| `call` to an actor that crashed | hangs | `rex_call` |
| `receive` inside `if`, or in a helper function, in JS | yields `undefined` | `javascript.go:2414` |

### Tooling and libraries (Steps 0, 6, 7)

| Repro | Result | Where |
|---|---|---|
| `GET /static/%2e%2e/rex.toml` | file served (router and Go mux tested separately) | `tea-rex/src/Router.rex:97` |
| `make test` | runs 46 of 228 Go tests | `test-all.sh:27` |
| `rex fmt` on a `"""` string | rewrites the string's contents | `formatter.go:88` |
| LSP on any file importing a package | false error | `lsp/server.go:268` |
| Error inside `"${...}"` | reported on line 1 | lexer |
| `rex check --target=browser` in tea-rex | fails on tea-rex's own name | `runCheck` |
