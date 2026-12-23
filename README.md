# RexLang

**Rex** is a functional language with algebraic data types, Hindley-Milner type inference, and pattern matching. It compiles to Go for native binaries and JavaScript for the browser. The goal is an Elm-style guarantee that a program that compiles does not crash. It is not there yet: `conformance/known_failures.txt` lists what does not work.

> Twenty years of language design opinions, vibe coded into existence in days. Elm's elegance. Erlang's actors. Go's speed. No human who fully understands this codebase — only our new AI overlords.

A type-safe HTTP server in 15 lines:

```rex
import Std:IO (println)
import Std:Result (Ok, Err)
import Std:Http.Server (serve, ok, html, json, text, segments, Request, Response)

handle : Request -> Response
handle req =
    match (req.method, segments req.path)
        when ("GET", []) ->
            html 200 "<h1>Welcome to Rex</h1>"
        when ("GET", ["api", "users"]) ->
            json 200 "[{\"name\": \"Alice\"}, {\"name\": \"Bob\"}]"
        when ("GET", ["hello", name]) ->
            text 200 "Hello, ${name}!"
        when _ ->
            text 404 "not found"

export main _ =
    match serve 3000 handle
        when Ok _ -> 0
        when Err e -> let println e in 1
```

## Install

```bash
go install github.com/maggisk/rexlang/cmd/rex@latest
```

Or build from source:

```bash
git clone https://github.com/maggisk/rexlang.git
cd rexlang && go build -o rex ./cmd/rex/
```

## Quick start

```bash
rex examples/io.rex                           # run a program
rex test examples/factorial.rex               # run the tests of a file
rex test                                      # run all tests of a project
rex test --target=browser                     # run them as JavaScript (needs Node.js)
rex build src/App.rex                         # make a program that runs without rex
rex build --target=browser src/Main.rex       # make JavaScript and a page, in dist/
rex types src/Main.rex                        # show the types of all definitions
rex check                                     # check a package for all its targets
rex fmt src                                   # format files
rex lsp                                       # start the language server
rex --help                                    # all commands and options
```

An error shows the place and, if there is a likely fix, what to write. One run lists every mistake that does not follow from another one:

```
-- NAME ERROR ── src/Main.rex:14:8 

unbound variable: lookup. There is one in Std:Map. To use it, write: import Std:Map (lookup)

    14| user = lookup 1 users
      |        ^^^^^^
```

## Editors

`rex lsp` is a language server. It shows mistakes while you write, types and doc comments under the cursor, an outline of the file and other places with the same name. It goes to definitions, also in packages and the standard library, completes names, exports of a module (`List.`) and fields of a record (`model.`), and formats.

Neovim 0.11 or later, in `init.lua`:

```lua
vim.filetype.add({ extension = { rex = "rex" } })
vim.lsp.config("rex", { cmd = { "rex", "lsp" }, filetypes = { "rex" }, root_markers = { "rex.toml" } })
vim.lsp.enable("rex")
```

Helix, in `languages.toml`:

```toml
[language-server.rex]
command = "rex"
args = ["lsp"]

[[language]]
name = "rex"
scope = "source.rex"
file-types = ["rex"]
roots = ["rex.toml"]
comment-token = "--"
language-servers = ["rex"]
```

## Go interop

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

In JavaScript, `src/Db.mjs` exports a function called `open`. See [docs/js-ffi-spec.md](docs/js-ffi-spec.md).

`rex check` checks a whole project for native and for the browser, says for each what it found, and fails if one of them has an error. `rex check --target=native` or `--target=browser` checks one. Files are only generated for a target if the project has companion files for it.

A project that is only meant for one target says so in its `rex.toml`, and `rex check` then checks that one:

```toml
[package]
name = "shop"
targets = ["native"]
```

Nothing else looks at `targets`, and it means nothing in a dependency.

## Language

### Primitives

```
42          -- Int
3.14        -- Float
"hello"     -- String
true        -- Bool
()          -- Unit

-- Number literal formats
0xFF        -- hex Int (255)
0o77        -- octal Int (63)
0b1010      -- binary Int (10)
1_000_000   -- underscores for readability
0xFF_00_FF  -- underscores work with all formats
3.141_592   -- underscores in floats too
1.5e-3      -- Float with an exponent (0.0015). 1e3 is one too, not an Int
```

### Numbers

`+ - * /` and unary `-` work on `Int` and on `Float`, but never on both at once. A function that only uses them works for either, which its type says with `Num`:

```
double x = x + x      -- inferred as: Num a => a -> a
double 4              -- 8
double 1.75           -- 3.5
```

`Num` is built in. It stands for `Int` and `Float`, and other types cannot join. A whole number such as `1` is always an `Int`, so write `1.0` for a `Float`, or convert with `toFloat` from `Std:Math`. A function for all numbers can use `fromInt` there: `fromInt 0` is whatever zero its caller needs. `%` works on `Int` only.

An `Int` has 64 bits in a native program. In JavaScript it is a plain number, and exact up to ±2^53 (9007199254740992). Beyond that a result is only close, and `parseInt` returns `Nothing` there. `sin`, `exp`, `pow` and the like come from the host, so their last digits can differ between the targets.

### Strings

A `String` is a list of Unicode code points. `length`, `charAt`, `substring` and the others count those on both targets, so `length "😀"` is 1. Strings are ordered by code points too.

In every kind of string, `\n`, `\r`, `\t`, `\\`, `\"` and `\$` stand for characters that are hard to write otherwise, and `\u{e9}` is the character with the number `e9`, in hexadecimal: `"caf\u{e9}"` is `"café"`. In a tagged template, it is `` \` `` in place of `\"`.

### Bindings and functions

```
x = 42
add x y = x + y                  -- curried automatically
fact n =
    if n == 0 then
        1
    else
        n * fact (n - 1)          -- self-recursion works automatically

-- Mutual recursion — just define them as separate bindings
isEven n = if n == 0 then true else isOdd (n - 1)
isOdd n = if n == 0 then false else isEven (n - 1)
```

`let (low, high) = (1, 10)` takes a tuple apart, at the top level too. So does `let Person { name = n } = alice` with a record. Other constructors need parentheses: `let (Card n) = card`.

Otherwise no `let` is needed at the top level — just `name params = body`. Self-recursion and mutual recursion are handled automatically. Definition order doesn't matter. Only functions can use each other in a circle; a constant that needs itself, as in `x = x + 1`, is an error.

A parameter can be a pattern in parentheses, in every function: at the top level, in a `let`, in an `impl` and in a lambda.

```
distance (x1, y1) (x2, y2) = sqrt (pow (x2 - x1) 2.0 + pow (y2 - y1) 2.0)

title (Card { title = t }) = t

people |> map (\(name, age) -> "${name} is ${age}")

counter () = spawn ...            -- () makes a function of it, so that each call starts an actor
```

A pattern that is a parameter has to match every value of its type. For `Just x`, a list or a number, give the parameter a name and use `match` in the function. A function has only one definition, and each name stands only once in its parameters.

Inside expressions, use `let`/`let rec` with `in`:

```
-- Let-block: multiple bindings with a single `in`
let
    a = 3
    b = 4
    square x = x * x
in square a + square b

-- let rec for local recursion
let rec loop n = if n == 0 then 0 else loop (n - 1) in loop 10
```

A line can also only do something. Then its type has to be `()`, so that no result gets lost unseen. `_ = e` ignores one on purpose:

```
let
    println "saving"
    send logger "saved"
    _ = writeFile "last.txt" name     -- an error does not matter here
in 0
```

`name <- e` takes the value out of an `Ok` or a `Just`. See [Error handling](#error-handling).

All lines start in the same column. What is indented further belongs to the line above. If there is only one, it can stand next to `let`.

### Pattern matching

```
match shape
    when Circle r ->
        3.14159 * r * r
    when Rect w h ->
        w * h
```

Patterns can have numbers, with a sign too, strings, `true` and `false`, tuples, lists, constructors and records inside each other: `when (-1, Just (Card { title = "a" })) ->`.

A `match` has to handle every value. When it does not, the error shows patterns for what is missing, also inside records and other constructors, such as `Just (Task { done = false })`. An arm that can never be reached gives a warning.

### Algebraic data types

```
type Shape = Circle float | Rect float float
type Tree a = Leaf | Node (Tree a) a (Tree a)
```

### Records

```
type Person = { name : String, age : Int }

alice = Person { name = "Alice", age = 30 }
bob = Person "Bob" 25           -- positional constructor
alice.name    -- "Alice"
(older alice).name       -- a field of anything in parentheses, without a space before the .

-- update (creates a new record)
bob2 = { alice | name = "Bob", age = 25 }

-- nested update via dot-path
type Address = { city : String, zip : String }
type PersonFull = { name : String, addr : Address }
p2 = { person | addr.city = "LA" }

-- pattern matching
match alice
    when Person { name = n } ->
        n

-- parametric records
type Pair a b = { fst : a, snd : b }
p = Pair { fst = 1, snd = "hello" }
p.fst    -- 1
```

Records are nominal — tied to a `type` declaration. The type name doubles as a positional constructor function (`Person "Alice" 30`), which supports partial application and can be passed as a higher-order function (e.g., `map2 Person ...`). Updates with `{ rec | field = val }` are immutable — they return a new record. Nested dot-paths (`addr.city`) recursively update inner records.

### Type aliases

```
type alias Name = String
type alias Predicate a = a -> Bool
type alias Pair a b = (a, b)
type alias IntList = [Int]
```

Type aliases are transparent — `Name` and `String` are fully interchangeable. They support type parameters and work with annotations.

### Lists and tuples

```
xs = [1, 2, 3]
pair = (42, "hello")

match xs
    when [] ->
        0
    when [h | t] ->
        h + sum t
```

### Pipe operator

```
[1, 2, 3, 4, 5]
    |> filter (\x -> x > 2)
    |> map (\x -> x * 10)
    |> sum
```

### String interpolation

```
name = "Rex"
version = 1
"Hello, ${name}! Version ${version}"    -- "Hello, Rex! Version 1"
"Escaped: \${not interpolated}"         -- "Escaped: ${not interpolated}"
"Expr: ${1 + 2 + 3}"                   -- "Expr: 6"
```

Everything that has a `Show` impl can stand inside `${...}`. Only functions have none, and so neither do `[f]` and `Just f`. A string is inserted as it is, and other values as `show` gives them, see [Traits](#traits-typeclasses). Strings without `${` are unchanged. Use `\$` to produce a literal `$`.

### Multi-line strings

```
poem = """
Roses are red
Violets are blue
"""

greeting = """
Hello, ${name}!
Welcome to RexLang.
"""
```

Triple-quoted strings (`"""..."""`) can span multiple lines. The first newline after the opening `"""` is stripped (so content starts on the next line). Escape sequences and `${expr}` interpolation work the same as regular strings. A lone `"` or `""` inside the string is fine — only `"""` closes it.

Use `dedent` from `Std:String` to strip common leading whitespace:

```
import Std:String (dedent)

html = dedent """
    <div>
        <p>hello</p>
    </div>
    """
-- "<div>\n    <p>hello</p>\n</div>\n"
```

### Type annotations

Type annotations are optional — RexLang has full type inference. But they serve as documentation and catch mistakes early:

```
double : Int -> Int
double x = x * 2

identity : a -> a
identity x = x

fact : Int -> Int
fact n =
    if n == 0 then
        1
    else
        n * fact (n - 1)
```

Annotations go on a separate line before the binding. The body is checked against the annotation, so it may not promise more than the body does: `f : a -> b` for `f x = x` is an error. It may promise less: `identity : Int -> Int` is fine.

What the annotation says is known inside the body. That matters when several records have a field of the same name:

```
type User = { name : String, age : Int }
type Pet = { name : String, kind : String }

greet : User -> String
greet u = "hi " ++ u.name
```

An annotation also has to say which traits it needs of its type variables, with `=>`. If it does not, the error shows the annotation that does:

```
sorted : Ord a => [a] -> [a]
sorted xs = sort xs
```

A definition in a `let` can have an annotation too, in the line above it. For `let rec`, and after `and`, both lines go below:

```
pairs : a -> [b] -> [(a, b)]
pairs x ys =
    let
        with : b -> (a, b)
        with y = (x, y)
        size : c -> Int
        size _ = 1
    in map with ys
```

A type variable that the annotation around it has too is the same type: `a` and `b` in `with` are the types that `pairs` works with. `c` is one of its own, so `size` works for every type. What `a` and `b` need, such as `Show a =>`, stands in the annotation of `pairs`. In a method, that goes for the type variables of the impl, such as the `a` in `impl Show (Box a)`, and what those need follows from the methods.

Every type in an annotation has to exist and have the right number of arguments. Type variables in a `type` declaration have to be listed on its left side.

### Traits (typeclasses)

```
trait Describable a where
    describe : a -> String

impl Describable Int where
    describe n = "the number " ++ show n
```

Every type has impls of `Show`, `Eq` and `Ord` from the start, and of `Encode` and `Decode` for [JSON](#json):

```
type Column = Todo | Doing Int | Done
type Card = { title : String, column : Column }

"${Card "Docs" (Doing 1)}"              -- "Card { title = Docs, column = Doing 1 }"
Card "Docs" Todo == Card "Docs" Todo    -- true
Todo < Doing 1 && Doing 1 < Doing 2     -- true: as declared, then by what is in them
sort [Done, Todo]                       -- [Todo, Done]
```

`==` and `!=` use `Eq`, `<`, `>`, `<=` and `>=` use `Ord`, and `"${...}"`, `print` and `println` use `Show`. A function in a value shows as `<function>`, and a value from the host language as its type, such as `<Pid>`. Neither can be compared, so a type that contains one has no `Eq` and no `Ord`, and the error names the field.

An impl of your own takes the place of the derived one, also where the type is in another one. It has to be in the module of the type. In an impl of `Eq` for a type, `==` between two values of that type is the impl itself, so compare what is in them (`eq a b = a == b` is an error). The same goes for `<` in `Ord`, and for `"${x}"`, `toString x` and `println x` in `Show`.

A type with an `Eq` of your own has no derived `Ord`, because that could put one of two values before the other that are equal. To sort such values, compare them with `<`, or use them as keys of a `Map`, write an impl of `Ord` too.

```
type Money = Cents Int

impl Show Money where
    show (Cents n) = "${n} cents"

"${[Cents 5]}"                          -- "[5 cents]"
```

Trait constraints are tracked at compile time. When a function uses a trait method, `==`, `<` or `${...}` on a polymorphic value, the constraint is inferred automatically and propagated to callers:

```
-- inferred as: Ord a => [a] -> [a]
mySort lst = sort lst

-- inferred as: Eq a => a -> a -> Bool
same x y = x == y

-- in an annotation, constraints have to be written (one or several)
showMin : (Ord a, Show a) => a -> a -> String
showMin x y =
    if x < y then
        show x
    else
        show y
```

The impl can also follow from what a method returns. If nothing says which type that is, it is an error, and you can write it in a signature or name the type:

```
trait Parse a where
    parse : String -> a

impl Parse Int where
    parse s = ...

parse "12" + 1          -- uses impl Parse Int
Int:parse "12"          -- the same, with the type in front
show (parse "12")       -- Error: cannot tell which impl of Parse 'parse' needs here
```

Such a choice can be passed on to callers. `two s = [parse s, parse s]` has the type `Parse a => String -> [a]`, and each use of `two` decides which `parse` runs.

That can also matter for a method that takes a value. `show []` is fine: whatever is in the list, there is none to show. But if a trait has both `write : a -> String` and `read : String -> a`, an impl for lists can need an impl for what is in them even if they are empty. So `write []` is an error, until something says what kind of list it is.

A definition without parameters has one value, so its uses have to agree about the type. It can still be used with every type if nothing has to be worked out for it, or if no trait is involved:

```
shower = show                        -- a function for every type that has an impl
label = prefixed "a"                 -- so is this, if prefixed has another parameter
line = parse (readLine "? ")         -- one value: reads one line
```

A signature with a constraint asks for something else. Then the definition is worked out for each use, with everything that it does, and can have another type each time:

```
empty : Ord k => M.Map k v
empty = M.fromList []                -- import Std:Map as M
```

Calling a constrained function with a type that lacks the required instance is a compile-time error:

```
sort [(\x -> x)]    -- Error: no Ord instance for type a -> a, because functions cannot be compared
```

### Imports and modules

```
-- Standard library (Std: namespace)
import Std:List (map, filter, foldl)
import Std:Map as M

m = M.fromList [("a", 1), ("b", 2)]
M.lookup "a" m    -- Just 1

-- User modules (resolved from src/ directory)
import Utils (double, greet)
import Lib.Helpers as H

H.sumDoubles [1, 2, 3]    -- 12
```

User modules use absolute paths from a `src/` directory in the project root. Dots map to directories: `import Lib.Helpers` resolves to `src/Lib/Helpers.rex`. The entry file must be inside `src/` for user module imports to work. Modules cannot import each other: the error shows the circle.

Types and traits are imported by name, like everything else. The constructors of a type have names of their own, so list those that you use. A record type and its constructor share one name. If you leave out an import of something that the standard library has, the error shows the line to write.

```
import Std:Maybe (Maybe, Just, Nothing)
import Pages.Home (Model, Msg, Clicked, update)

first : [a] -> Maybe a
```

With a name for the module, all of it is available, also in types and patterns:

```
import Pages.Home as Home

step : Home.Msg -> Home.Model -> Home.Model
step msg model =
    match msg
        when Home.Clicked n ->
            Home.Model { count = n }
        when _ ->
            Home.update msg model
```

Two modules can both define a type called `Model`. They are different types, and an error that involves both says which one it means.

A name means the innermost thing that has it: a parameter or `let` hides an import, and your own definitions, types and traits hide those that are always there, such as `show` or `Ordering`. Two different things with one name in the same module, for example an import and a definition, are an error.

Trait impls are not imported. They apply everywhere.

A module can have files for one target, next to the one for all: `Page.browser.rex` and `Page.native.rex` add definitions to `Page.rex`. What both of them have to define is declared in `Page.rex` with `platform`:

```
-- Page.rex
export platform setTitle : String -> ()

greet name = setTitle "Hello, ${name}"

-- Page.browser.rex
import Std:Js (jsGlobal, jsSet, jsFromString)
import Std:Result (withDefault)

setTitle title =
    let
        document = jsGlobal "document" |> withDefault (jsFromString "")
        _ = jsSet "title" document (jsFromString title)
    in ()

-- Page.native.rex
setTitle _ = ()
```

The type of `setTitle` is the declared one on both targets. A file that does not define it, or defines it with another type, is an error when you compile for that target, and `rex check` finds it for both. The definition needs no signature and no `export`. It can be an `external`, and then `rex check` wants its companion function on that target. A type in the declaration has to be the same on both targets, so it cannot come from a file for one target, of this module or another. For something of the host, write `external type Handle` in `Page.rex`. `platform` is not a keyword: elsewhere it is a name like any other.

A page cannot read files, listen on a port or see the environment. A program for the browser that can reach `readFile`, for example, does not compile, and the error shows the place in your code that leads there. Importing a module that also has functions for native programs is fine, as long as the program cannot reach them. It is the same for the externals of packages: one that has no version for a target can only be used on the other.

### Packages

Rex uses `rex.toml` for project dependencies:

```toml
[dependencies]
mylib = { git = "https://github.com/user/mylib.git", ref = "main" }
utils = { path = "../utils" }
```

```bash
rex init                             # create rex.toml
rex install                          # fetch all dependencies
rex install https://github.com/u/pkg main  # add a git dependency
rex install ../utils                 # add a local path dependency
```

Import package modules with the package name as namespace:

```
import mylib:Parser (parse, fromString)
import utils:Helpers as H
```

The name of a package has letters (a-z), digits, `-` and `_`, and starts with a letter. Since `-` is a minus in a program, the others write `_` for it: the package `lib-a` is `lib_a` in their `[dependencies]` and in `import lib_a:Text`.

Git dependencies are cloned to `rex_modules/`. If that fails, the version you had stays. Path dependencies resolve directly.

To work on a package and your project at the same time, use your own copy of it. That goes into a `rex.local.toml` next to `rex.toml`, which is only for you, so keep it out of Git:

```toml
[overrides]
mylib = { path = "../mylib" }
```

Every package that needs `mylib` gets this one then, whatever its `rex.toml` says.

A package can have dependencies of its own. `rex install` fetches those too. A program can contain only one version of a package. If two packages ask for different ones, or one asks for a version from Git and the other for a directory, `rex install` is an error that says which, and adds nothing to `rex.toml`. An override can decide for both. If `rex_modules` does not have what `rex.toml` asks for, because somebody changed the file since, every command that compiles gives a warning, until you run `rex install`. A package from Git can only have path dependencies inside its own repository.

Inside a package, `import Html` is always its own module, also if your project has one of that name.

### Exports

Use `export` to make bindings visible to importers. Place it on its own line before the definition:

```
export add
add x y = x + y

helper x = x * 2       -- not exported (module-internal)
```

For types and traits, use `export type` / `export trait` inline:

```
export type Shape = Circle Float | Rect Float Float
```

### Opaque types

Use `export opaque type` to export a type without its constructors. Consumers can use the type in annotations but can't construct or destructure values directly — they must go through your exported functions:

```
-- Email.rex
export opaque type Email = Email String

export
make : String -> Email
make s = Email s

export
toString : Email -> String
toString (Email s) = s
```

From the outside:

```
import Email (Email, make, toString)

email : Email                       -- OK: the name of the type
email = make "alice@example.com"    -- OK: smart constructor
s = toString email                  -- OK: exported accessor
x = Email "hack"                    -- Error: the type Email is opaque
```

Works with both ADTs and records. For opaque records, field access (`.field`) is also blocked. Everybody can show, compare and encode the values, but only the module itself can decode them, because a derived decoder does not know what `make` checks. With an `impl Decode Email` in the module, everybody can.

### Entry point

Programs run with `./rex file.rex` need a `main` function that returns an exit code:

```
import Std:IO (println)

main args =
    let println "Hello, ${args}!"
    in 0
```

`main` must have type `List String -> Int`. It gets the command-line arguments: `./rex file.rex a b` prints `Hello, [a, b]!`. In a browser the list is empty. Write `main _ = 0` if you do not need them.

All that comes after the file belongs to the program, also what looks like an option. Those of rex come before it: `./rex --safe file.rex --verbose`.

Only declarations are allowed at the top level — bare expressions like `1 + 2` are rejected.

### Built-in test framework

```
double x = x * 2

test "double works" =
    assert (double 5 == 10)
    assert (double 0 == 0)
```

A test has the same kinds of lines as a `let`: `let name = e` for a definition, and others only do something, such as `assert` or `println`. A comparison without `assert` is an error, because nothing would check it.

Run with `rex test` (no `main` required):

```bash
./rex test myfile.rex
./rex test --target=browser myfile.rex   # the same tests as JavaScript
```

The second form runs on Node.js and prints the same results. A test that can reach something which a browser does not have is skipped and says so: `SKIP: home — Std:Env.getEnv is not available on the browser target`.

Tests are parsed and type-checked in normal mode but only executed with `rex test`. Test bodies are isolated — bindings don't leak.

### Error handling

IO functions return `Result` instead of raising; `getEnv` returns `Maybe`:

```
import Std:IO (readFile)
import Std:Result (withDefault)

contents = withDefault "" (readFile "data.txt")
```

In a `let`, `<-` takes the value out of an `Ok`. On an `Err` the `let` ends there and gives that `Err`, so nothing after it runs:

```
import Std:IO (println, readFile, writeFile)
import Std:Result (Result, Ok)
import Std:String (length)

copy : String -> String -> Result Int String
copy from to =
    let
        text <- readFile from
        _ <- writeFile to text
        println "copied ${from}"
    in Ok (length text)
```

This is a `match` with an arm `when Err e -> Err e`, written shorter. So what comes after such a line has to be a `Result` too, with the same type of error (`mapErr` from `Std:Result` converts one). Only the `let` ends, and not the function around it. The same works for `Maybe`, where `Nothing` ends the `let`.

A result that is neither used nor passed on is an error. Write `_ = e` to ignore it.

### JSON

Every type can be written and read as JSON, on both targets in the same way:

```
import Std:Json (encodeString)

type Column = Todo | Doing | Done
type Card = { id : Int, title : String, column : Column, due : Maybe Int }

encodeString (Card 1 "Docs" Done Nothing)
-- {"id": 1, "title": "Docs", "column": "Done"}

Card:decode "{\"id\": 1, \"title\": \"Docs\", \"column\": \"Done\"}"
-- Ok (Card 1 "Docs" Done Nothing)

Card:decode "{\"id\": 1, \"title\": \"Docs\", \"column\": \"Gone\"}"
-- an Err, for which errorToString says
-- column: expected one of the constructors Todo, Doing, Done, but got "Gone"
```

A record is an object, and a list or tuple an array. A type in which no constructor has arguments is a string, any other an object with the constructor in `$tag`: `{"$tag": "Rgb", "0": 1, "1": 2, "2": 3}`. A field that is a `Maybe` is left out for `Nothing`, and can be missing or `null` when it is read. Fields that a type does not have are ignored. [The spec](docs/derive-spec.md#5-wire-format) has all of it.

What was written comes back the same, except for an `Int` beyond ±(2^53 - 1), a `Float` that is NaN or infinite, a `Json` object with a key twice, and values that are more than 500 levels deep. A list is one level, however long it is.

`encode` and `decoder` are methods of the traits `Encode` and `Decode`. An impl of your own, in the module of the type, takes the place of the derived one:

```
import Std:Json (Encode, JStr)
import Std:Json.Decode (Decode, map, string)

impl Encode Color where
    encode color = JStr (colorToString color)

impl Decode Color where
    decoder = map colorFromString string
```

Which `decoder` you get follows from the type, so it also works in a function for any type, and together with decoders that you write:

```
load : Decode a => String -> Result [a] DecodeError
load text = decodeString (field "items" decoder) text
```

### Actors

An actor is a function that runs on its own and has a mailbox. `spawn` starts one and returns its address, a `Pid a` for messages of type `a`. The actor gets the same address, to read its mailbox with `receive`:

```
import Std:IO (println)
import Std:Process (Pid, spawn, send, receive, call)

type Msg = Inc | Get (Pid Int)

counter = spawn \me ->
    let rec loop n =
        match receive me
            when Inc ->
                loop (n + 1)
            when Get reply ->
                let send reply n
                in loop n
    in loop 0

export
main _ =
    let
        send counter Inc
        println "${call counter Get}"       -- 1
    in 0
```

`send` never waits. `call` sends a message that says where the answer goes, and waits for it. `receiveTimeout` waits for a limited time, and `monitor` sends a message once another actor has ended.

If an actor fails, it prints why, and the others go on. A `call` of an actor that has ended fails too, and `tryCall` returns `Err ActorDied` instead. The same program does the same in a browser. [docs/actors-spec.md](docs/actors-spec.md) has all the rules.

### `todo` — development placeholders

Use `todo` as a placeholder for unfinished code. It type-checks as any type but fails at runtime:

```
handle x = todo "implement error handling"
```

The compiler warns whenever `todo` appears, also in a module or package that the program imports. `rex file.rex` allows it (dev mode), but `rex build` and `rex test` reject it — so `todo` can't slip into production builds.

### Comments

```
-- single line comment
```

### Where the grammar needs help

Some things that one would expect to work are syntax errors, and the message does not always say why. This is what to write:

| Not | But |
|---|---|
| `Just { task \| done = true }` | `Just ({ task \| done = true })`. After a function, as in `f { task \| done = true }`, it works without |
| `when Just Task { done = true } ->` | `when Just (Task { done = true }) ->`. In an expression, `Just Task { ... }` works |
| `when [Just n \| rest] ->`, `when [Task { done = true } \| rest] ->` | `when [(Just n) \| rest] ->`, `when [(Task { done = true }) \| rest] ->` |
| `when first :: rest ->` | `when [first \| rest] ->` |
| `when Just -1 ->` | `when Just (-1) ->`, as in an expression. In a tuple, a list or a field, `-1` needs no parentheses |
| `let Card n = card` | `let (Card n) = card`. Only a record needs no parentheses |
| `\Task { name = n } -> n`, `owner Task { name = n } = n` | `\(Task { name = n }) -> n`, `owner (Task { name = n }) = n` |
| `x<-1` at the start of a line of a `let` or a test | `x < -1`. There, `<-` takes a value out of a `Result`. Everywhere else, `x<-1` compares |
| a definition in a `let` with parameters in the next line | all parameters in the line of the name, or it looks like a call with a definition below it |
| `-1` in the column of a `let` or a test, to go on with the line above | `- 1`. Without the space, `-1` begins a line of its own there, except inside `(...)`, `[...]` and `{...}` |
| `Task { ... }.name`, `(owner task) .name` | `(Task { ... }).name`, `(owner task).name` |
| `let x : Int = 1`, `let rec go : Int -> Int` | the signature in a line of its own, right above the definition, and both below the `let`, `let rec` or `and` |
| `import Std:List` | `import Std:List (map)` or `import Std:List as List` |
| `type Shape = Dot \| Box { width : Int }` | a type of its own for the record: `type Size = { width : Int }` and `type Shape = Dot \| Box Size` |

## Style

Branch bodies always go on the next indented line — never on the same line as `->`, `then`, or `else`. Inspired by Elm.

```
if n == 0 then
    []
else
    n :: countdown (n - 1)
```

## Type safety

RexLang's type system (Hindley-Milner) catches type errors at compile time —
before your program runs. The goal is to eliminate runtime errors entirely.

What the type system catches today:

- Type mismatches — wrong argument types, applying non-functions, arithmetic on strings
- Unbound variables — referencing names that don't exist
- Module errors — importing non-existent modules or unexported names
- Annotations that promise more than the code does, or leave out a trait it needs
- Unknown types, missing type arguments, undeclared type variables
- Values that a `match`, a `let` pattern or a parameter does not handle, also inside records
- Comparing functions, or values that contain them, with `==` or `<`
- One actor used with two types of messages
- A trait method for which nothing says which impl to use

What can still fail at runtime (each prints one line, such as `error: division by zero`, and a program ends with exit code 1):

- **`error`** — stops what is running, with a text of your own
- **`todo`** — development placeholder. The compiler warns, and `build`/`test`/`compile` reject it
- **Division by zero** — `x / 0` (value-dependent, inherently runtime). Use `try` from `Std:Result` to recover:

```
import Std:Result (try, Ok, Err, DivisionByZero, ModuloByZero)

match try (\_ -> 10 / 0)
    when Ok n ->
        n
    when Err (DivisionByZero) ->
        0
    when Err (ModuloByZero) ->
        0
```

- **Deep recursion** — a function that calls itself at its end is a loop and needs no stack, and neither do functions that call each other there. Other recursion uses the stack: some millions of calls are fine in a native binary, some thousands in JavaScript (more in code that can wait for a message). That includes calls for which the compiler does not know the function: a trait method for a type parameter, as in `step x` with `x : a`, and a value, as in `let next = count (n - 1) in next acc`.
- **An actor that has ended** — `call` fails if it gets no answer any more. `tryCall` returns a `Result`.
- **Reading another actor's mailbox** — only an actor itself can `receive` from its mailbox, so `main` cannot at all.
- **Waiting for ever** — if `main` waits for an answer, and every actor waits too, the program fails and says so.

IO operations like `readFile` and `getEnv` don't crash — they return `Result` or `Maybe`.

## Standard library

A function gives the same in a native program and in a browser, but for what comes from the host and depends on its version: the last digits of `sin`, `pow` and the like, the rules of time zones (local times in `Std:DateTime`), and upper and lower case of letters that are new in Unicode. Some functions are only native, because a page cannot do what they do.

| Module | Contents |
| --- | --- |
| `Std:List` | `map`, `filter`, `foldl`, `foldr`, `take`, `drop`, `reverse`, `append`, `concat`, `flatMap`, `filterMap`, `zip`, `zipWith`, `unzip`, `sort`, `sortBy`, `unique`, `intersperse`, `partition`, `sum`, `product`, `any`, `all`, `isEmpty`, `repeat`, `range`, `head`, `tail`, `last`, `init`, `nth`, `find`, `indexedMap`, `maximum`, `minimum`, `length` |
| `Std:Map` | AVL tree sorted map: `insert`, `lookup`, `remove`, `member`, `update`, `size`, `isEmpty`, `filter`, `map`, `foldl`, `foldr`, `fromList`, `toList`, `singleton`, `keys`, `values` |
| `Std:Maybe` | `Maybe`, `Just`, `Nothing`, `isNothing`, `isSome`, `fromMaybe`, `map`, `andThen`, `withDefault`, `filter`, `orElse` |
| `Std:Result` | `Ok`/`Err`, `map`, `mapErr`, `andThen`, `withDefault`, `isOk`, `isErr`, `try` (catch div/mod by zero), `RuntimeError` ADT |
| `Std:Convert` | `toResult` (Maybe→Result), `toMaybe` (Result→Maybe), `fromMaybe` (Maybe→Result) |
| `Std:Json` | `parse` (String → Result Json String, where the error says line and column, and objects keep their order), `stringify` (Json → String), `encodeNull`, `encodeBool`, `encodeNum`, `encodeStr`, `encodeArr`, `encodeObj`, `getField`; the trait `Encode`, which every type has, and `encodeString`; `type Json = JNull \| JBool Bool \| JStr String \| JNum Float \| JArr [Json] \| JObj [(String, Json)]` |
| `Std:Json.Decode` | Elm-style decoder combinators: `decodeString`, `field`, `at`, `index`, `string`, `int`, `float`, `bool`, `null`, `list`, `dict`, `map`, `map2`, `decode`, `with`, `andThen`, `oneOf`, `maybe`, `succeed`, `fail`; structured `DecodeError` record with path tracking; `errorToString`; the trait `Decode` with `decoder`, which every type has |
| `Std:String` | `length`, `toUpper`, `toLower`, `trim`, `split`, `join`, `toString`, `contains`, `startsWith`, `endsWith`, `isEmpty`, `charAt`, `substring`, `indexOf`, `replace`, `take`, `drop`, `repeat`, `padLeft`, `padRight`, `words`, `lines`, `charCode`, `fromCharCode`, `parseInt`, `parseFloat`, `dedent` |
| `Std:Math` | `fromInt`, `toFloat`, `abs`, `min`, `max`, `pow`, `sqrt`, trig, `log`, `exp`, `pi`, `e`, `clamp`, `degrees`, `radians`, `logBase` |
| `Std:IO` | `print`, `println` (both give `()`); only native: `readLine`, `fileExists`, and `readFile`, `writeFile`, `appendFile`, `listDir` (return `Result`) |
| `Std:Env` | `getEnv` (returns `Maybe`), `getEnvOr` — only native |
| `Std:Process` | `spawn`, `send`, `receive`, `receiveTimeout`, `call`, `tryCall`, `monitor` — actor-model concurrency with typed messages ([rules](docs/actors-spec.md)) |
| `Std:Parallel` | `pmap`, `pmapN`, `numCPU` — parallel map over lists using actors; bounded parallelism via chunking |
| `Std:Stream` | Lazy streams: `fromList`, `repeat`, `iterate`, `from`, `range`, `map`, `filter`, `flatMap`, `take`, `drop`, `takeWhile`, `dropWhile`, `zip`, `zipWith`, `toList`, `foldl`, `head`, `isEmpty`, `indexedMap` — supports infinite sequences |
| `Std:Net` | TCP networking: `tcpListen`, `tcpAccept`, `tcpConnect`, `tcpRead`, `tcpWrite`, `tcpClose`, `tcpCloseListener` — opaque `Listener`/`Conn` types; all operations return `Result`; only native |
| `Std:Random` | Pure seed-based RNG (`rngMake`, `rngInt`, `rngFloat`, `rngBool`, `rngList`) and actor facade (`randomInt`, `randomFloat`, `randomBool`, `shuffle`) — xorshift32; opaque `Rng` type |
| `Std:Bitwise` | `bitAnd`, `bitOr`, `bitXor`, `bitNot`, `shiftLeft`, `shiftRight` — bitwise operations on `Int` |
| `Std:DateTime` | `now`, `fromMillis`, `fromParts`, `fromLocalParts`, `parse`, `toMillis`, `toParts`, `toLocalParts`, `format`, `formatLocal`, `weekday`, `add`, `sub`, `diff`; duration constructors `milliseconds`, `seconds`, `minutes`, `hours`, `days`; opaque `Instant`/`Duration` types, `DateTimeParts` record, `Weekday` ADT. `parse` gives an error for days and times that do not exist, such as 2023-02-29 |
| `Std:Http.Server` | `httpServe` — HTTP server with pattern matching on `(method, segments path)` for routing; `Request`/`Response` records; response helpers. The server itself is only native |
| `Std:Js` | Browser JS FFI: `JsRef` opaque type, `jsGlobal`, `jsGet`, `jsSet`, `jsCall`, `jsNew`, `jsCallback`, `jsFrom*`/`jsTo*` conversions, `jsNull` — browser-only via target overlay |

## Examples

| File | Description |
| --- | --- |
| `examples/factorial.rex` | Recursive factorial |
| `examples/fibonacci.rex` | Recursive Fibonacci |
| `examples/adt.rex` | Algebraic data types |
| `examples/pattern_match.rex` | Pattern matching on multiple types |
| `examples/negative_patterns.rex` | Negative numbers in patterns |
| `examples/higher_order.rex` | Higher-order functions |
| `examples/pipe.rex` | Pipe operator `\|>` |
| `examples/list.rex` | List stdlib |
| `examples/tuple.rex` | Tuples and destructuring |
| `examples/param_patterns.rex` | Patterns as parameters |
| `examples/mutual_recursion.rex` | Mutual recursion (auto-detected) |
| `examples/derive.rex` | Showing, comparing and ordering types, and their JSON, without writing impls |
| `examples/traits.rex` | Traits, parameterized instances, and compile-time constraint tracking |
| `examples/map.rex` | `Std:Map` sorted map |
| `examples/interpolation.rex` | String interpolation with `${expr}` |
| `examples/import.rex` | Module imports (selective and qualified) |
| `examples/maybe.rex` | `Maybe` type from `Std:Maybe` |
| `examples/io.rex` | Printing with `Std:IO` |
| `examples/string.rex` | String stdlib |
| `examples/math.rex` | Math stdlib |
| `examples/floats.rex` | Float arithmetic |
| `examples/modulo.rex` | Modulo operator |
| `examples/short_circuit.rex` | `&&` and `\|\|` only evaluate their right side when it matters |
| `examples/annotations.rex` | Optional type annotations |
| `examples/type_alias.rex` | Type aliases: simple, parametric, function types |
| `examples/records.rex` | Records: creation, access, update, nested dot-paths |
| `examples/fields_after_parens.rex` | Fields of what a function gives: `(owner task).name` |
| `examples/actors.rex` | Actor-model concurrency with `Std:Process`: a counter, and an actor that fails |
| `examples/chat_actors.rex` | A chat room with actors |
| `examples/parallel.rex` | Parallel map with `Std:Parallel` |
| `examples/stream.rex` | Lazy streams with `Std:Stream` |
| `examples/multiline.rex` | Multi-line strings with `"""` |
| `examples/tagged_template_html.rex` | A tagged template that escapes HTML |
| `examples/number_literals.rex` | Hex, octal, binary literals, underscores and exponents |
| `examples/let_block.rex` | Let-blocks with multiple bindings |
| `examples/let_records.rex` | Taking records apart in a `let` |
| `examples/local_signatures.rex` | Type annotations for definitions in a `let` |
| `examples/let_lines.rex` | Lines of a `let` that only do something, and `<-` for `Result` and `Maybe` |
| `examples/forward_ref.rex` | Forward references between top-level bindings |
| `examples/testing.rex` | Built-in test framework |
| `examples/json_decode.rex` | JSON decoder combinators with `Std:Json.Decode` |
| `examples/json_api.rex` | Typed records from JSON strings |
| `examples/http.rex` | HTTP server with `Std:Http.Server` |
| `examples/tcp_echo.rex` | TCP echo server with `Std:Net` and `Std:Process` |
| `examples/user_modules/` | User module imports with `src/` directory, and a module with files for each target (`platform`) |

## Running tests

```bash
./rex test internal/stdlib/rexfiles/List.rex   # tests of one stdlib module
./rex test --only="length" myfile.rex          # run only matching tests
go test ./conformance                            # programs with known results, on both targets
make test                                        # everything; needs Node.js
```

`conformance/cases/` holds small programs with their expected result, which run natively and as JavaScript. What does not work yet is listed in `conformance/known_failures.txt`. The suite fails when anything else fails, and also when something on the list works, so the list is always current.

## Roadmap

### Language

- [x] Records — nominal records with field access, pattern matching, update syntax with nested dot-paths
- [x] String interpolation — `"hello ${name}"` with `Show` trait dispatch
- [x] Multi-line strings — `"""..."""` triple-quoted strings
- [x] Type aliases — `type alias Name = String`
- [x] `Show`, `Eq` and `Ord` for every type, without writing impls
- [x] Traits v2 — parameterized instances (`impl Show (List a)`), compile-time constraint tracking (`Ord a => ...`)
- [x] Exhaustiveness checking — reject non-exhaustive `match` at compile time, with examples of what is missing; refutable `let` patterns rejected; warnings for unreachable arms
- [x] `Num` — arithmetic for `Int` and `Float` in one function
- [x] `external type` — types of the host language
- [x] `rex types` — show inferred types for all bindings in a file (`./rex types src/Main.rex`)
- [x] Type annotations — optional `add : Int -> Int -> Int` before a binding, also in a `let`
- [x] Let-blocks — `let` with indented bindings terminated by `in`
- [x] Lines that only do something, and `<-` for `Result` and `Maybe`, in `let`
- [x] Bare top-level bindings — `name params = body` (no `let` needed); implicit self and mutual recursion
- [x] `todo` builtin — development placeholder; allowed in `rex file.rex`, rejected by `build`/`test`/`compile`
- [x] User modules — import your own `.rex` files from `src/` directory
- [x] Platform declarations — `platform name : Type` says what the files for each target define; `rex check` checks both targets
- [x] Qualified names — `Home.update`, `Home.Msg` and `when Home.Clicked n ->` for what a module exports
- [x] Opaque types — `export opaque type Email = Email String`; type name available for annotations, constructors hidden from importers

### Stdlib

- [x] JSON — `Std:Json` with ADT, `parse`/`stringify`, encode/decode helpers
- [x] JSON of every type without code — `encodeString`, `Card:decode`, `decoder`
- [x] JSON decoder combinators — `Std:Json.Decode` with Elm-style `field`, `map2`, `oneOf`, `andThen`, `list`, `dict`, `maybe`
- [x] TCP networking — `Std:Net` with `tcpListen`, `tcpAccept`, `tcpConnect`, `tcpRead`, `tcpWrite`, `tcpClose`, `tcpCloseListener`
- [x] Random numbers — `Std:Random` with pure seed-based API and actor facade; `randomInt`, `randomFloat`, `randomBool`, `shuffle`
- [x] Date/Time — `Std:DateTime` with `Instant`/`Duration` opaque types, Temporal-inspired API, pure Rex calendar math
- [x] HTTP server — `Std:Http.Server` with `Request`/`Response` records and pattern-matching routing
- [x] JS FFI — `Std:Js` with `JsRef` opaque type for browser interop (browser-only via target overlay)

### Tooling

- [x] `rex types` — type query for files
- [x] Installable `rex` CLI (`go install`)
- [x] Error messages with the exact place, and all independent mistakes in one run
- [x] `rex fmt` — whitespace, blank lines and imports; it never changes what a program means
- [x] Language server — errors, types, definitions, outline, completion, formatting
- [x] Package system — `rex.toml` with git and path dependencies, also of packages; `rex init`, `rex install`

### Compilation

- [x] IR (A-normal form) — calls with all arguments, traits as dictionaries and tail calls as loops, for both backends
- [x] Go backend — `rex file.rex` compiles to Go, builds a native binary, and runs it; all stdlib and user modules supported; actors as goroutines with mailboxes of any size
- [x] JS backend — `rex build --target=browser` emits `Main.mjs` + `index.html`; actors run by a small scheduler; `Std:Js` FFI for browser APIs

## Simmering

Ideas worth keeping in mind but not yet committed to. May never happen.

- **Point-free operator sections** — named operator functions (`add`, `mul`, …) enable `foldl add 0` and `map (mul 2)` without lambdas, but asymmetric operators are a trap: `map (sub 1)` reads "subtract 1" but computes `\x -> 1 - x`. Several languages solve this differently: Haskell has `(- 1)` operator sections; Scala uses `_` as a positional placeholder so `map(_ - 1)` unambiguously means `\x -> x - 1`; Elixir uses `&` capture (`&(&1 - 1)`).

- **Extensible records (row polymorphism)** — functions over "any record with field `x`". Elm has a restricted form (read-only narrowing, no field addition/deletion); PureScript has full row polymorphism. The cost is type system complexity — error messages get harder and the inference machinery grows. Traits already cover many of the same use cases. Worth revisiting only if plain records prove genuinely limiting in practice.
- **List fusion** — the compiler could detect `map |> filter |> take` chains and fuse them into a single pass, eliminating intermediate lists. Until then, an explicit `Std:Stream` module provides opt-in lazy evaluation. If fusion lands, `Stream` becomes unnecessary for finite pipelines (but remains useful for infinite sequences).
- **Tagged templates** — backtick-delimited literals with a tag prefix: `` html`<div onClick={handler}>{content}</div>` ``. The parser desugars the template into typed function calls at compile time (not a runtime string). Each `{expr}` hole is a real Rex expression, fully typechecked. Different tags (html, sql, regex, …) could provide different desugaring strategies. Backticks are only valid with a tag — no untagged template literals. Enables JSX-like HTML authoring without contaminating the core expression grammar.
