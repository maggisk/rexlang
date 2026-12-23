# Go FFI: Library Development Support

## Problem

Library authors (rex-db, tea-rex) can't verify their Go companion code compiles.
Today companions have `//go:build ignore` and only compile when an app imports
them. Typos in type names, wrong field access, missing imports — all discovered
late.

Companion code references types that don't exist as Go source:
- Runtime types: `RexList`, `Tuple2` (from the Rex runtime)
- Module types: `Rex_SqlValue_SqlText` (from the library's own Rex types)

## Solution

Generate the missing Go source files so companions compile during library dev.

### Generated files

Given a library with `rex.toml` containing `[package] name = "db"`:

```
rex-db/
  rex.toml
  src/
    Db.rex               # defines type SqlValue, external rawOpen, etc.
    Db.go                # companion — references RexList, Rex_SqlValue_*
    Db.types.go          # GENERATED, COMMITTED — Go types for SqlValue ADT
    rex_runtime.go       # GENERATED, COMMITTED — RexList, Tuple2, etc.
  go.mod                 # GENERATED, COMMITTED — from [go.requires] in rex.toml
  go.sum                 # GENERATED, COMMITTED
```

Generated files are committed to the repo (like `go.sum` or protobuf stubs).
This means Go LSP works immediately after clone — no setup step needed.
CI verifies freshness: `rex check && git diff --exit-code`.

**1. `<Module>.types.go`** — for each module with a companion file and types, next to `<Module>.rex`

Contains Go struct/interface definitions for types with explicit `type`
declarations (ADTs and records) in that Rex module. They have the same names and shapes
as in a program (`codegen/gotypes.go`).

Their fields have the type `any`, whatever the
Rex type is. What is in there has the Go type of
its Rex type: an `int64` for an Int, a `*RexList` for a list. So companion code uses
type assertions: `row.Name.(string)`. Records are structs, and other types are an
interface with a struct for each constructor.

A module without a companion file gets none. Its types are not meant for companion code: in a
program they have fields with real types, can be pointers or numbers, and their form can change. If
a companion file has to look into a type, declare that type in a module with a companion file, which
is one with externals. Earlier versions wrote a `.types.go` for every module with types. `rex check` removes
those of other modules, unless something is in them that rex did not write.

Phantom/opaque-handle types like `Connection` that appear in `external`
signatures but have no `type` declaration are NOT generated — they're `any`
at the Go level and don't need struct definitions.

Example `Db.types.go`:
```go
package db

type Rex_SqlValue interface{ tagRex_SqlValue() int }

type Rex_SqlValue_SqlText struct{ F0 any } // a string
func (Rex_SqlValue_SqlText) tagRex_SqlValue() int { return 0 }

type Rex_SqlValue_SqlInt struct{ F0 any } // an int64
func (Rex_SqlValue_SqlInt) tagRex_SqlValue() int { return 1 }

// ... etc
```

**2. `rex_runtime.go`** — one per directory that contains companion `.go` files

Named `rex_runtime.go` (not `rex.go`) to avoid case-insensitive filesystem
collisions on macOS — a module named `Rex.rex` with companion `Rex.go`
would conflict with `rex.go` on HFS+/APFS.

Contains the Rex runtime types that companion code needs, and the types of the
Prelude (`Rex_Ordering`), and of `Std:Maybe` and `Std:Result` if the library imports
them. NOT the full runtime — just what companions actually reference:

```go
package db

type RexList struct {
    Head any
    Tail *RexList
}

type Tuple2 struct{ F0, F1 any }
type Tuple3 struct{ F0, F1, F2 any }
type Tuple4 struct{ F0, F1, F2, F3 any }

func rex__apply(f any, arg any) any // applies a function of Rex to one argument
func rex_fail(msg string) error     // panic(rex_fail("no such row")) fails like error does in Rex
```

No `rex_showFloat`, actor primitives, etc. — those are called by generated code,
not by companions.

**3. `go.mod`** — at library root, from `[go.requires]`

```
module rexlib/db
go 1.24
require modernc.org/sqlite v1.37.1
```

Module path is synthetic (`rexlib/<name>`) — it only exists so `go build`
can resolve imports during library dev. Never published as a Go module.

`go mod tidy` runs as part of `rex check`, which may add indirect
dependencies to `go.mod`. This is expected — commit the result.

### Companion format change

Drop `//go:build ignore`. Use the library's package name:

```go
// Before (current)
//go:build ignore

package main

import "database/sql"
func db_Db_rawOpen(path string) (any, error) { ... }
```

```go
// After
package db

import "database/sql"
func db_Db_rawOpen(path string) (any, error) { ... }
```

Stdlib companions (`internal/stdlib/rexfiles/`) keep `//go:build ignore` — they're
embedded in the binary and compiled differently.

### New command: `rex check`

Run in a library directory:

```bash
cd rex-db && rex check
```

It checks the project for native and then for the browser (see `js-ffi-spec.md`). `rex check --target=native` only does the first,
and so does `rex check` with `targets = ["native"]` in the `[package]` section of `rex.toml`. It is this:

1. Rex type-check all `.rex` files. **Abort on failure** — generated types
   would be garbage from a partially-checked program.
2. Generate `rex_runtime.go` in each directory containing companions
3. Generate `<Module>.types.go` for each module with a companion file and `type` declarations
4. Generate `go.mod` at library root from `[go.requires]`
5. Run `go mod tidy` (fetches third-party Go deps)
6. Run `go build ./src/...` to verify compilation
7. Report success or Go compiler errors, and list the externals that only a `.mjs` file has: `Only for the browser target: Dom.draw`. An external that
   neither file has is an error, and so is one that `platform` declares and that has no Go function

For CI: `rex check` exits non-zero if Rex type-checking fails for one of the targets, or Go compilation does.

If no companion `.go` files exist, skip Go compilation (pure Rex library).

### App build changes

`Result.Go` in `internal/compile/native.go` collects the files of an app. When
copying library companions:

1. Read companion `.go` file
2. Rewrite package declaration: `(?m)^package\s+\w+` → `package main`
3. Write it to the build folder of the program as `<pkg>_<module>_rex.go`

**Names of types**: a type of a module that has a companion is called
`Rex_<Type>`, and so are those of the Prelude, `Std:Maybe` and `Std:Result`
(`Rex_Ordering_LT`, `Rex_Maybe_Just`, `Rex_Result_Ok`). A type of any other module
is called `Rex_<pkg>__<Module>__<Type>`, because two modules can have a type of the
same name. Two modules with companions and a type of the same name cannot be in one
program: the compiler says so. `rex check` uses the same names.

**Names in companion files**: in a program, all Go files are one package. Whatever Rex adds to it starts with `rex`, `Rex`, `Std_` or `Tuple`, also
the names of its imports. A companion file can call its own functions, types, variables and imports anything else, but not `main`, and not what the code of Rex
needs of Go: the types `any`, `bool`, `byte`, `error`, `float64`, `int`, `int64`, `rune`, `string`, `uint`, `uint8`, `uint16` and `uintptr`, the functions `append`, `len`,
`make`, `panic` and `recover`, and `true`, `false` and `nil`. `rex check` says so, and so does the compiler. Other names of Go are fine, such as `min`, `cap`, `copy` or `print`. Two
companion files in one program still must not declare the same thing.

**The types of companion functions** are those of the table in the README, for parameters and for results: an
Int is an `int64`, a Float a `float64`, a String a `string`, a Bool a `bool`, a list a `*RexList`, and
everything else an `any`. A function that returns an `any` for one of the first five is rejected, also if the right value
is in there: with an `any`, a wrong type would only show when the code runs. For what is an `any`, the result
can also be the struct itself (`Rex_Row`).

**If Go does not accept it**: `externals.go` has the functions between the program and
its companion files. An error there means that a companion function does not have the
type that the external asks for, and the compiler shows the right one. It also says if
the mistake is in a companion file, with the line, or its own.

**What goes wrong** ([actors-spec.md](actors-spec.md) has the rules): `panic(rex_fail("no such row"))` is like `error "no such row"` in Rex.
It ends what is running, the program or an actor or a request, and prints `error: no such row`. Any other panic ends the same
things, but its stack trace is printed too. In a goroutine that the companion has started itself, either of them ends the program with Go's message and exit code 2, as always
in Go, unless the companion recovers. That is also so for a failure of a Rex function that runs there, such as a division by zero. If something can go wrong that the
caller may want to handle, return an `error` instead.

**A value of the wrong type**: where the external says that the result is a tuple or of a declared type, Rex checks that it is, and the message names
the external. It does not look inside: for an external of type `Maybe Int` or `[Int]` with a string inside, the program fails
where it uses that string, with what Go says about it (`interface conversion: interface {} is string, not int64`) and a stack trace.

**Functions of Rex**: `rex__apply(f, x)` gives one argument to a function that the companion has got, and returns the result
or the function for the next one. Whatever calls it, such a function is no actor, also not if an actor has called the companion, so
`receive` fails in it. It can use other actors, and it can run in any goroutine, at any time, also from a timer or a thread of C.

**If main waits for an actor**, and all actors wait too, the program fails, because nothing can happen any more. Rex does not know what a companion file is going
to do, so it does not say that in a program with an external that can get something to wake an actor with: one with a function, a `Pid` or a type parameter anywhere in its
type. There `main` waits, and only Go can notice that nothing comes (see rule 14 in [actors-spec.md](actors-spec.md)).

**Functions without a result**: a companion function for an external with the result `()`
can return anything or nothing at all. The program gets `()`.

Types and runtime are generated centrally in the build dir:
- `runtime.go`, `actors.go` and the package `who` — full runtime (superset of `rex_runtime.go`)
- Type definitions emitted in `main.go` — covers ALL modules from app + deps

Library-local `rex_runtime.go` and `*.types.go` are NOT copied to the build dir.
They served their purpose during library dev; the app build regenerates everything.

---

## The `rex_runtime.go` sharing question

The worry: library companions are written against library-local `rex_runtime.go`.
At app build time, they're compiled against `runtime.go` in `.cache/rex-build/`.
Are the types guaranteed to match?

### Why it works

**Same compiler, same types.** `rex_runtime.go` and `runtime.go` are both
generated by the Rex compiler. The type definitions are identical because they
come from the same Go source code (`internal/codegen/runtime.go`).
`rex_runtime.go` is a strict subset of `runtime.go`.

**No separate compilation.** Rex libraries don't produce binary artifacts.
At app build time, everything is recompiled from source. The library's
`rex_runtime.go` is discarded — `runtime.go` takes its place. As long as the
shapes match (guaranteed by construction), companion code compiles against
either one.

**What could go wrong:**

1. *Compiler version mismatch* — Library author runs `rex check` with Rex v1,
   app builds with Rex v2 which changed `RexList`'s field names. The companion
   references `.Head` but v2 renamed it to `.Val`.

   This is a backwards-incompatible change to the runtime. It would break
   everything, not just library dev. The fix is: don't break runtime types
   (or bump a major version). Same contract as any language runtime.

2. *Stale generated files* — Author runs `rex check`, edits types in `.rex`,
   doesn't re-run `rex check`. The `*.types.go` is stale. Go LSP shows errors.

   Self-correcting: the author re-runs `rex check` to fix it. Stale types
   never affect app builds (types are always regenerated).

### What `rex_runtime.go` must NOT contain

- **Functions** other than `rex__apply` and `rex_fail` (`rex_showFloat`, etc.) — companions never call
  these. Including them would create a maintenance surface. If we later change
  their implementation, we'd need to worry about library-local copies. To show or
  compare a value of any type, a companion would need the impl for it, and it gets
  none. So a Rex function around the external does that and passes on the text, like
  `println` in Std:IO.

- **Actor types** (`RexPid`) — if a library needs actor FFI,
  we add `RexPid` to `rex_runtime.go` later. Not needed for any current use case.

- **Import statements** — `rex_runtime.go` should have zero imports. The types are
  self-contained (`any`, `*RexList`, primitive Go types). This eliminates
  dependency issues.

### What `rex_runtime.go` MUST contain

The minimal set of types that companion code references:

| Type | Why companions need it |
|------|----------------------|
| `RexList` | List params/returns in external functions |
| `Tuple2` | Tuple params/returns |
| `Tuple3` | Tuple params/returns |
| `Tuple4` | Tuple params/returns |
| `Tuple5`, … | Larger ones, for the sizes that the types and externals of the library have |
| `Rex_Ordering`, `Rex_Maybe`, `Rex_Result` and their constructors | Results of external functions |
| `rex__apply` | Functions that an external gets |
| `rex_fail` | Failures that look like those of Rex |

If we later find companions need more runtime types, we add them to
`rex_runtime.go` AND ensure `runtime.go` still defines the same types (which
it will, since `rex_runtime.go` is generated from a subset of the same source).

---

## Cross-module type references

A companion may need types from OTHER modules in the same library.
E.g., a `Query.go` companion that references types from `Db.rex`.

Since all companions in `src/` share one Go package, all `*.types.go` files
are visible to all companions in the same directory. So this works if the other module
has a companion file too. Otherwise it has no `*.types.go`, see above.

For nested modules (`src/Http/Server.go` needing types from `src/Db.rex`):
this doesn't work because Go treats subdirectories as separate packages.

**Decision: Go FFI companions must be in the same directory** (typically `src/`).
Nested Rex modules can exist but can't have Go companions that reference types
from other directories. This covers all current use cases. If needed later,
we can add a flattened dev-build approach.

---

## Migration

1. Library companions: remove `//go:build ignore`, change `package main` →
   `package <name>`. One-time manual change.
2. App build: update companion copy logic — replace build-tag stripping with
   regex-based package-name rewrite. Update BOTH code paths (run + build).
3. Run `rex check` in each library to generate files, commit them.

---

## Decisions

- **go.mod location**: library root. `go build ./src/...` from root. Keeps
  `go.mod` next to `rex.toml` — both config files in one place.

- **Companion format**: drop `//go:build ignore`, use `package <name>` from
  rex.toml. Breaking change — acceptable since we're pre-public with only
  1-2 libraries.

- **Generated file naming**: `rex_runtime.go` (not `rex.go`) to avoid
  case-insensitive collision with `Rex.go` on macOS.

- **Type generation scope**: only types with explicit `type` declarations
  (ADTs + records). Phantom types in `external` signatures are `any`.
  Their fields have the type `any` — same as app build.

- **Cross-package type references**: not supported during library dev.
  Companions reference only their own library's types + runtime types.
  At app build time, the flat build dir makes all types available.
  If needed later, could add `replace` directives in generated `go.mod`
  pointing to dependency paths from `rex.toml`.

- **Generated files committed**: no gitignore. Go LSP works on clone.
  CI checks freshness via `rex check && git diff --exit-code`.

---

## Open questions

1. **Auto-generate on `rex install`?** When someone runs `rex install` in a
   library, should it also generate types? Probably yes — they may be about
   to edit companions.

2. **`go build` vs `go vet`?** `go vet` is faster (no linking) but `go build`
   catches more issues. Probably `go build` for correctness.
