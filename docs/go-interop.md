# Go interop

Rex compiles to Go, and values have real Go types. This is what Go functions for a Rex module get and return:

| Rex | Go |
|---|---|
| `Int` | `int64` |
| `Float` | `float64` |
| `String` | `string` |
| `Bool` | `bool` |
| `List a` | `*RexList` (cons cells) |
| `(a, b)` | `Tuple2{F0, F1 any}` |
| `Result ok err` | `(T, error)` — `Ok v` → `(v, nil)`, `Err e` → `(zero, e)` |
| `Maybe a` | `*T` — `Just v` → `&v`, `Nothing` → `nil` |
| ADTs | `any`, with a struct per constructor in it |
| Records | `any`, with a struct with exported fields in it |
| `()` | nothing, or anything: Rex does not look at it |

That is so for the types of a module with a companion file, and for those of the Prelude, `Std:Maybe` and `Std:Result`. The types of other modules are not meant for Go code: they can be pointers or numbers, and their form can change.

Write Go builtins with `external` in .rex files and companion `.go` files:

```rex
-- in String.rex
external length : String -> Int
```

```go
// in string.go
func Std_String_length(s string) int64 {
    return int64(utf8.RuneCountInString(s))
}
```

Values that only the host language understands, such as a database handle, need a type with a name. Declare it with `external type`. It has no definition in Rex, so Rex code can pass its values around but not look inside:

```rex
import Std:Result (Result)

export external type Connection

export external open : String -> Result Connection String
```

The Go function for an external is called after the package, the module and the external: `db_Db_open` for `open` in `src/Db.rex` of the package `db`, in the file `src/Db.go` next to it. The same file can use the types of its module: `Rex_SqlValue` for `type SqlValue`, and `Rex_SqlValue_SqlText` for its constructor `SqlText`. `rex check` generates these types next to the file, so that your editor knows them. Names that start with `rex` or `Rex` belong to Rex.

In JavaScript, `src/Db.mjs` exports a function called `open`. See [js-ffi-spec.md](js-ffi-spec.md).

`rex check` checks a whole project for native and for the browser, says for each what it found, and fails if one of them has an error. `rex check --target=native` or `--target=browser` checks one. Files are only generated for a target if the project has companion files for it.

A project that is only meant for one target says so in its `rex.toml`, and `rex check` then checks that one:

```toml
[package]
name = "shop"
targets = ["native"]
```

Nothing else looks at `targets`, and it means nothing in a dependency.

How to write a package with Go code, step by step: [go-ffi-library-dev.md](go-ffi-library-dev.md).
