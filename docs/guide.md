# The Rex language

All of the language, with examples. The examples are tests: `conformance/docs_test.go` compiles them, runs them natively, and compares what comes out with the comment behind an expression. Some use names from modules that they do not import here, to stay short.

To try something, put it into a file with a `main`, or into a `test`, and run that with `rex file.rex` or `rex test file.rex`.

[Values](#primitives) · [Functions](#bindings-and-functions) · [Patterns](#pattern-matching) · [Types](#algebraic-data-types) · [Annotations](#type-annotations) · [Traits](#traits-typeclasses) · [Modules](#imports-and-modules) · [Packages](#packages) · [Tests](#built-in-test-framework) · [Errors](#error-handling) · [JSON](#json) · [HTTP](#asking-http-servers) · [Actors](#actors) · [What can fail](#type-safety) · [Standard library](#standard-library)

## Primitives

```rex
42          -- 42
3.14        -- 3.14
"hello"     -- "hello"
true        -- true
()          -- ()

-- Other ways to write a number
0xFF        -- 255
0o77        -- 63
0b1010      -- 10
1_000_000   -- 1000000
0xFF_00_FF  -- 16711935
3.141_592   -- 3.141592
1.5e-3      -- 0.0015
1e3         -- 1000.0
```

## Numbers

`+ - * /` and unary `-` work on `Int` and on `Float`, but never on both at once. A function that only uses them works for either, and has the type `Num a => a -> a`:

```rex
double x = x + x

double 4        -- 8
double 1.75     -- 3.5
```

`Num` is built in. It stands for `Int` and `Float`, and other types cannot join. A whole number such as `1` is always an `Int`, so write `1.0` for a `Float`, or convert with `toFloat` from `Std:Math`. A function for all numbers can use `fromInt` there: `fromInt 0` is whatever zero its caller needs. `%` works on `Int` only.

An `Int` has 64 bits in a native program. In JavaScript it is a plain number, and exact up to ±2^53 (9007199254740992). Beyond that a result is only close, and `parseInt` returns `Nothing` there. `sin`, `exp`, `pow` and the like come from the host, so their last digits can differ between the targets.

## Strings

A `String` is a list of Unicode code points. `length`, `charAt`, `substring` and the others count those on both targets, so `length "😀"` is 1. Strings are ordered by code points too.

In every kind of string, `\n`, `\r`, `\t`, `\\`, `\"` and `\$` stand for characters that are hard to write otherwise, and `\u{e9}` is the character with the number `e9`, in hexadecimal: `"caf\u{e9}"` is `"café"`. In a tagged template, it is `` \` `` in place of `\"`.

## Bindings and functions

<!-- with
import Std:List (map)
-->
```rex
x = 42

add x y = x + y

fact n =
    if n == 0 then
        1
    else
        n * fact (n - 1)

-- Functions can use each other, in any order
isEven n = if n == 0 then true else isOdd (n - 1)
isOdd n = if n == 0 then false else isEven (n - 1)

map (add 1) [1, 2, 3]       -- [2, 3, 4]
fact 5                      -- 120
isEven 10                   -- true
```

`let (low, high) = (1, 10)` takes a tuple apart, at the top level too. So does `let Person { name = n } = alice` with a record. Other constructors need parentheses: `let (Card n) = card`.

Otherwise no `let` is needed at the top level — just `name params = body`. Self-recursion and mutual recursion are handled automatically. Definition order doesn't matter. Only functions can use each other in a circle; a constant that needs itself, as in `x = x + 1`, is an error.

A parameter can be a pattern in parentheses, in every function: at the top level, in a `let`, in an `impl` and in a lambda.

<!-- with
import Std:List (map)
import Std:Math (sqrt, pow)
import Std:Process (Pid, spawn, receive)

type Card = { title : String }

count : Int -> Pid Int -> ()
count n me = count (n + receive me) me
-->
```rex
distance (x1, y1) (x2, y2) = sqrt (pow (x2 - x1) 2.0 + pow (y2 - y1) 2.0)

title (Card { title = t }) = t

counter () = spawn (count 0)        -- () makes a function of it, so that each call starts an actor

distance (0.0, 0.0) (3.0, 4.0)      -- 5.0
[("Ann", 40)] |> map (\(name, age) -> "${name} is ${age}")    -- ["Ann is 40"]
```

A pattern that is a parameter has to match every value of its type. For `Just x`, a list or a number, give the parameter a name and use `match` in the function. A function has only one definition, and each name stands only once in its parameters.

Inside expressions, use `let`/`let rec` with `in`:

```rex
-- Several definitions with one `in`
let
    a = 3
    b = 4
    square x = x * x
in square a + square b      -- 25

-- `let rec` for a function that uses itself
let rec sumTo n = if n == 0 then 0 else n + sumTo (n - 1) in sumTo 10     -- 55
```

A line can also only do something. Then its type has to be `()`, so that no result gets lost unseen. `_ = e` ignores one on purpose:

<!-- with
import Std:IO (println, writeFile)
import Std:Process (send)
-->
```rex
save logger name =
    let
        println "saving"
        send logger "saved"
        _ = writeFile "last.txt" name     -- an error does not matter here
    in 0
```

`name <- e` takes the value out of an `Ok` or a `Just`. See [Error handling](#error-handling).

All lines start in the same column. What is indented further belongs to the line above. If there is only one, it can stand next to `let`.

## Pattern matching

<!-- with
type Shape = Circle Float | Rect Float Float
-->
```rex
area shape =
    match shape
        when Circle r ->
            3.14159 * r * r
        when Rect w h ->
            w * h

area (Rect 2.0 3.0)     -- 6.0
```

Patterns can have numbers, with a sign too, strings, `true` and `false`, tuples, lists, constructors and records inside each other: `when (-1, Just (Card { title = "a" })) ->`.

Arms that do the same can be one, with `|` between the patterns:

```rex
type Shape = Circle Float | Square Float | Rect Float Float | Dot

isRound shape =
    match shape
        when Circle _ | Dot ->
            true
        when Square _ | Rect _ _ ->
            false

width shape =
    match shape
        when Circle size
            | Square size
            | Rect size _ ->
            size
        when Dot ->
            0.0
```

The first alternative that matches counts. All of them need the same variables, with the same types. Inside of another pattern they have parentheses: `Just (Red | Green)`, and `[(Red | Green), x]` in a list, where `[a | b]` is a first element and the rest.

A `match` has to handle every value. When it does not, the error shows patterns for what is missing, also inside records and other constructors, such as `Just (Task { done = false })`. An arm that can never be reached gives a warning.

## Algebraic data types

```rex
type Shape = Circle Float | Rect Float Float
type Tree a = Leaf | Node (Tree a) a (Tree a)
```

## Records

```rex
type Person = { name : String, age : Int }

alice = Person { name = "Alice", age = 30 }
bob = Person "Bob" 25

older person = { person | age = person.age + 1 }

alice.name              -- "Alice"
(older alice).age       -- 31

-- A path changes a record inside of another one
type Address = { city : String, zip : String }
type Customer = { name : String, addr : Address }

moved : Customer -> Customer
moved c = { c | name = "Ann", addr.city = "LA" }

-- In a pattern, fields can be left out
nameOf (Person { name = n }) = n

-- With type parameters
type Pair a b = { fst : a, snd : b }

p = Pair { fst = 1, snd = "hello" }
p.fst                   -- 1
```

Records are nominal — tied to a `type` declaration. The type name doubles as a positional constructor function (`Person "Alice" 30`), which supports partial application and can be passed as a higher-order function (e.g., `map2 Person ...`). Updates with `{ rec | field = val }` are immutable — they return a new record. Nested dot-paths (`addr.city`) recursively update inner records.

## Type aliases

```rex
type alias Name = String
type alias Predicate a = a -> Bool
type alias Pair a b = (a, b)
type alias IntList = [Int]
```

Type aliases are transparent — `Name` and `String` are fully interchangeable. They support type parameters and work with annotations.

## Lists and tuples

```rex
xs = [1, 2, 3]
pair = (42, "hello")

sum list =
    match list
        when [] ->
            0
        when [h|t] ->
            h + sum t

sum xs          -- 6
0 :: xs         -- [0, 1, 2, 3]
```

The last element can have a comma behind it, so that a new line below it changes no other one. That goes for tuples, records and imports too, also in patterns and types:

```rex
colors = [
    "red",
    "green",
]
```

## Pipe operator

<!-- with
import Std:List (filter, map, sum)
-->
```rex
[1, 2, 3, 4, 5]
    |> filter (\x -> x > 2)
    |> map (\x -> x * 10)
    |> sum                      -- 120
```

## String interpolation

```rex
name = "Rex"
version = 1

"Hello, ${name}! Version ${version}"    -- "Hello, Rex! Version 1"
"Escaped: \${not interpolated}"         -- "Escaped: \${not interpolated}"
"Expr: ${1 + 2 + 3}"                    -- "Expr: 6"
```

Everything that has a `Show` impl can stand inside `${...}`. Only functions have none, and so neither do `[f]` and `Just f`. A string is inserted as it is, and other values as `show` gives them, see [Traits](#traits-typeclasses). Strings without `${` are unchanged. Use `\$` to produce a literal `$`.

## Multi-line strings

```rex
poem = """
Roses are red
Violets are blue
"""

greeting name = """
Hello, ${name}!
Welcome to Rex.
"""

greeting "Ann"      -- "Hello, Ann!\nWelcome to Rex.\n"
```

Triple-quoted strings (`"""..."""`) can span multiple lines. The first newline after the opening `"""` is stripped (so content starts on the next line). Escape sequences and `${expr}` interpolation work the same as regular strings. A lone `"` or `""` inside the string is fine — only `"""` closes it.

Use `dedent` from `Std:String` to strip common leading whitespace:

```rex
import Std:String (dedent)

html = dedent """
    <div>
        <p>hello</p>
    </div>
    """

html        -- "<div>\n    <p>hello</p>\n</div>\n"
```

## Type annotations

Type annotations are optional — RexLang has full type inference. But they serve as documentation and catch mistakes early:

```rex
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

```rex
type User = { name : String, age : Int }
type Pet = { name : String, kind : String }

greet : User -> String
greet u = "hi " ++ u.name
```

An annotation also has to say which traits it needs of its type variables, with `=>`. If it does not, the error shows the annotation that does:

<!-- with
import Std:List (sort)
-->
```rex
sorted : Ord a => [a] -> [a]
sorted xs = sort xs
```

A definition in a `let` can have an annotation too, in the line above it. For `let rec`, and after `and`, both lines go below:

<!-- with
import Std:List (map)
-->
```rex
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

## Traits (typeclasses)

```rex
trait Describable a where
    describe : a -> String

impl Describable Int where
    describe n = "the number ${n}"

describe 3      -- "the number 3"
```

Every type has impls of `Show`, `Eq` and `Ord` from the start, and of `Encode` and `Decode` for [JSON](#json):

<!-- with
import Std:List (sort)
-->
```rex
type Column = Todo | Doing Int | Done
type Card = { title : String, column : Column }

"${Card "Docs" (Doing 1)}"              -- "Card { title = Docs, column = Doing 1 }"
Card "Docs" Todo == Card "Docs" Todo    -- true
Todo < Doing 1 && Doing 1 < Doing 2     -- true
sort [Done, Todo]                       -- [Todo, Done]
```

`==` and `!=` use `Eq`, `<`, `>`, `<=` and `>=` use `Ord`, and `"${...}"`, `print` and `println` use `Show`. A function in a value shows as `<function>`, and a value from the host language as its type, such as `<Pid>`. Neither can be compared, so a type that contains one has no `Eq` and no `Ord`, and the error names the field.

An impl of your own takes the place of the derived one, also where the type is in another one. It has to be in the module of the type. In an impl of `Eq` for a type, `==` between two values of that type is the impl itself, so compare what is in them (`eq a b = a == b` is an error). The same goes for `<` in `Ord`, and for `"${x}"`, `toString x` and `println x` in `Show`.

A type with an `Eq` of your own has no derived `Ord`, because that could put one of two values before the other that are equal. To sort such values, compare them with `<`, or use them as keys of a `Map`, write an impl of `Ord` too.

```rex
type Money = Cents Int

impl Show Money where
    show (Cents n) = "${n} cents"

"${[Cents 5]}"      -- "[5 cents]"
```

The compiler works out which traits a function needs of a type variable, and passes that on to its callers:

<!-- with
import Std:List (sort)
-->
```rex
-- Ord a => [a] -> [a]
smallestFirst list = sort list

-- Eq a => a -> a -> Bool
same x y = x == y

-- An annotation has to say it, for one trait or several
showMin : (Ord a, Show a) => a -> a -> String
showMin x y =
    if x < y then
        show x
    else
        show y
```

The impl can also follow from what a method returns. If nothing says which type that is, it is an error, and you can write it in a signature or name the type:

<!-- with
import Std:Maybe (withDefault)
import Std:String (parseInt)
-->
```rex
trait Parse a where
    parse : String -> a

impl Parse Int where
    parse text = parseInt text |> withDefault 0

impl Parse Bool where
    parse text = text == "yes"

parse "12" + 1          -- 13
Int:parse "12"          -- 12
show (parse "12")       -- Error: cannot tell which impl of Parse 'parse' needs here
```

Such a choice can be passed on to callers. `two s = [parse s, parse s]` has the type `Parse a => String -> [a]`, and each use of `two` decides which `parse` runs.

That can also matter for a method that takes a value. `show []` is fine: whatever is in the list, there is none to show. But if a trait has both `write : a -> String` and `read : String -> a`, an impl for lists can need an impl for what is in them even if they are empty. So `write []` is an error, until something says what kind of list it is.

A definition without parameters has one value, so its uses have to agree about the type. It can still be used with every type if nothing has to be worked out for it, or if no trait is involved:

<!-- with
import Std:IO (readLine)
import Std:Maybe (withDefault)

prefixed : Show a => String -> a -> String
prefixed text x = "${text}${x}"

trait Parse a where
    parse : String -> a

impl Parse Int where
    parse _ = 1
-->
```rex
shower = show                        -- a function for every type that has an impl
label = prefixed "a"                 -- so is this, since prefixed has another parameter
line = parse (withDefault "" (readLine "? "))    -- one value: this reads one line
next = line + 1
```

A signature with a constraint asks for something else. Then the definition is worked out for each use, with everything that it does, and can have another type each time:

```rex
import Std:Map as M

empty : Ord k => M.Map k v
empty = M.fromList []
```

Calling a constrained function with a type that lacks the required instance is a compile-time error:

<!-- with
import Std:List (sort)
-->
```rex
sort [\x -> x]      -- Error: no Ord instance for type
```

## Imports and modules

```rex
-- Main.rex
import Std:List (map, filter, foldl)
import Std:Map as M
import Utils (double)
import Lib.Helpers as H

ages = M.fromList [("Ann", 40), ("Bob", 25)]

M.member "Ann" ages             -- true
H.sumOfDoubles [1, 2, 3]        -- 12
double 4                        -- 8

-- Utils.rex
export
double x = x * 2

-- Lib/Helpers.rex
import Std:List (foldl)
import Utils (double)

export
sumOfDoubles list = foldl (\sum x -> sum + double x) 0 list
```

User modules use absolute paths from a `src/` directory in the project root. Dots map to directories: `import Lib.Helpers` resolves to `src/Lib/Helpers.rex`. The entry file must be inside `src/` for user module imports to work. Modules cannot import each other: the error shows the circle.

Types and traits are imported by name, like everything else. The constructors of a type have names of their own, so list those that you use. A record type and its constructor share one name. If you leave out an import of something that the standard library has, the error shows the line to write.

```rex
-- Main.rex
import Std:Maybe (Maybe, Just, Nothing)
import Pages.Home (Model, Msg, Clicked, update)

first : [a] -> Maybe a
first list =
    match list
        when [] ->
            Nothing
        when [x|_] ->
            Just x

click : Model -> Model
click model = update (Clicked 1) model

-- Pages/Home.rex
export type Model = { count : Int }
export type Msg = Clicked Int | Reset

export
update : Msg -> Model -> Model
update msg model =
    match msg
        when Clicked n ->
            { model | count = model.count + n }
        when Reset ->
            { model | count = 0 }
```

With a name for the module, all of it is available, also in types and patterns:

```rex
-- Main.rex
import Pages.Home as Home

step : Home.Msg -> Home.Model -> Home.Model
step msg model =
    match msg
        when Home.Clicked n ->
            Home.Model { count = n }
        when _ ->
            Home.update msg model

-- Pages/Home.rex
export type Model = { count : Int }
export type Msg = Clicked Int | Reset

export
update : Msg -> Model -> Model
update _ model = model
```

Two modules can both define a type called `Model`. They are different types, and an error that involves both says which one it means.

A name means the innermost thing that has it: a parameter or `let` hides an import, and your own definitions, types and traits hide those that are always there, such as `show` or `Ordering`. Two different things with one name in the same module, for example an import and a definition, are an error.

Trait impls are not imported. They apply everywhere.

A module can have files for one target, next to the one for all: `Page.browser.rex` and `Page.native.rex` add definitions to `Page.rex`. What both of them have to define is declared in `Page.rex` with `platform`:

```rex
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

## Packages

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

```text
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

## Exports

Use `export` to make bindings visible to importers. Place it on its own line before the definition:

```rex
export
add x y = x + y

helper x = x * 2        -- only this module knows it
```

For types and traits, use `export type` / `export trait` inline:

```rex
export type Shape = Circle Float | Rect Float Float
```

## Opaque types

Use `export opaque type` to export a type without its constructors. Consumers can use the type in annotations but can't construct or destructure values directly — they must go through your exported functions:

```rex
-- Main.rex
import Email (Email, make, toString)

email : Email
email = make "alice@example.com"

toString email          -- "alice@example.com"

x = Email "hack"        -- Error: opaque

-- Email.rex
export opaque type Email = Email String

export
make : String -> Email
make s = Email s

export
toString : Email -> String
toString (Email s) = s
```


Works with both ADTs and records. For opaque records, field access (`.field`) is also blocked. Everybody can show, compare and encode the values, but only the module itself can decode them, because a derived decoder does not know what `make` checks. With an `impl Decode Email` in the module, everybody can.

## Entry point

Programs run with `rex file.rex` need a `main` function that returns an exit code:

```rex
import Std:IO (println)

main args =
    let println "Hello, ${args}!"
    in 0
```

`main` must have type `List String -> Int`. It gets the command-line arguments: `rex file.rex a b` prints `Hello, [a, b]!`. In a browser the list is empty. Write `main _ = 0` if you do not need them.

All that comes after the file belongs to the program, also what looks like an option. Those of rex come before it: `rex --safe file.rex --verbose`.

Only declarations are allowed at the top level — bare expressions like `1 + 2` are rejected.

## Built-in test framework

```rex
double x = x * 2

test "double works" =
    assert (double 5 == 10)
    assert (double 0 == 0)
```

A test has the same kinds of lines as a `let`: `let name = e` for a definition, and others only do something, such as `assert` or `println`. A comparison without `assert` is an error, because nothing would check it.

If an `assert` compares two values and that is false, the message shows both:

```text
FAIL: double works — assert failed at line 4
    left:  10
    right: 11
```

Run with `rex test` (no `main` required):

```bash
rex test myfile.rex
rex test --target=browser myfile.rex   # the same tests as JavaScript
```

The second form runs on Node.js and prints the same results. A test that can reach something which a browser does not have is skipped and says so: `SKIP: home — Std:Env.getEnv is not available on the browser target`.

Tests are parsed and type-checked in normal mode but only executed with `rex test`. Test bodies are isolated — bindings don't leak.

## Error handling

IO functions return `Result` instead of raising; `getEnv` returns `Maybe`:

```rex
import Std:IO (readFile)
import Std:Result (withDefault)

contents = withDefault "" (readFile "data.txt")
```

In a `let`, `<-` takes the value out of an `Ok`. On an `Err` the `let` ends there and gives that `Err`, so nothing after it runs:

```rex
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

## JSON

Every type can be written and read as JSON, on both targets in the same way:

<!-- with
import Std:Result (Ok, Err)
-->
```rex
import Std:Json (encodeString)
import Std:Json.Decode (errorToString)
import Std:Maybe (Maybe, Nothing)
import Std:Result (mapErr)

type Column = Todo | Doing | Done
type Card = { id : Int, title : String, column : Column, due : Maybe Int }

docs = Card 1 "Docs" Done Nothing
read text = Card:decode text |> mapErr errorToString

encodeString docs
    -- "{\"id\": 1, \"title\": \"Docs\", \"column\": \"Done\"}"

read """{"id": 1, "title": "Docs", "column": "Done"}"""
    -- Ok docs

read """{"id": 1, "title": "Docs", "column": "Gone"}"""
    -- Err "column: expected one of the constructors Todo, Doing, Done, but got \"Gone\""
```

A record is an object, and a list or tuple an array. A type in which no constructor has arguments is a string, any other an object with the constructor in `$tag`: `{"$tag": "Rgb", "0": 1, "1": 2, "2": 3}`. A field that is a `Maybe` is left out for `Nothing`, and can be missing or `null` when it is read. Fields that a type does not have are ignored. [The spec](derive-spec.md#5-wire-format) has all of it.

What was written comes back the same, except for an `Int` beyond ±(2^53 - 1), a `Float` that is NaN or infinite, a `Json` object with a key twice, and values that are more than 500 levels deep. A list is one level, however long it is.

`encode` and `decoder` are methods of the traits `Encode` and `Decode`. An impl of your own, in the module of the type, takes the place of the derived one:

<!-- with
type Color = Red | Green

colorToString : Color -> String
colorToString color =
    match color
        when Red ->
            "r"
        when Green ->
            "g"

colorFromString : String -> Color
colorFromString text = if text == "r" then Red else Green
-->
```rex
import Std:Json (Encode, JStr)
import Std:Json.Decode (Decode, map, string)

impl Encode Color where
    encode color = JStr (colorToString color)

impl Decode Color where
    decoder = map colorFromString string
```

Which `decoder` you get follows from the type, so it also works in a function for any type, and together with decoders that you write:

<!-- with
import Std:Json.Decode (Decode, DecodeError, decodeString, decoder, field)
import Std:Result (Result)
-->
```rex
load : Decode a => String -> Result [a] DecodeError
load text = decodeString (field "items" decoder) text
```

## Asking HTTP servers

`getJson` asks a server, waits for the answer, and reads its JSON as the type that the program needs:

<!-- with
import Std:Result (Result, Ok)
-->
```rex
import Std:Http.Client (HttpError, getJson)

type Repo = { full_name : String, stargazers_count : Int }

stars : String -> Result Int HttpError
stars name =
    let repo <- getJson "https://api.github.com/repos/${name}"
    in Ok repo.stargazers_count
```

`postJson url value` sends a value as JSON and reads the answer in the same way. Every other request is put together, and `fetch` sends it:

<!-- with
import Std:Result (Result)
type Card = { title : String }
-->
```rex
import Std:Http.Client (HttpError, fetch, readJson, request, withHeader, withJson, withTimeout)

save : String -> Card -> Result Card HttpError
save token card =
    let
        response <-
            request "PUT" "https://example.com/cards/1"
            |> withHeader "Authorization" "Bearer ${token}"
            |> withJson card
            |> withTimeout 5000
            |> fetch
    in readJson response
```

`fetch` gives `Ok` for every status. For `readJson`, `getJson` and `postJson`, one that is not from 200 to 299 is an error. An `HttpError` is `NoAnswer`, `TimedOut`, `BadStatus` or `BadBody`, and `errorText` puts it into words. A request has 30 seconds, unless it says something else. Several at once are `pmap getJson urls`.

This works natively and in a browser. But a page can only read answers of its own server, and of others that permit it. And the handler of an event cannot wait: it starts an actor that asks. [The spec](http-client-spec.md) has all rules.

## Actors

An actor is a function that runs on its own and has a mailbox. `spawn` starts one and returns its address, a `Pid a` for messages of type `a`. The actor gets the same address, to read its mailbox with `receive`:

```rex
import Std:IO (println)
import Std:Process (Pid, spawn, send, receive, call)

type Msg = Inc | Get (Pid Int)

counter =
    spawn \me ->
        let rec
            loop n =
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

If an actor fails, it prints why, and the others go on. A `call` of an actor that has ended fails too, and `tryCall` returns `Err ActorDied` instead. The same program does the same in a browser. [actors-spec.md](actors-spec.md) has all the rules.

## `todo` — development placeholders

Use `todo` as a placeholder for unfinished code. It type-checks as any type but fails at runtime:

```text
handle request = todo "answer the request"
```

The compiler warns whenever `todo` appears, also in a module or package that the program imports. `rex file.rex` allows it (dev mode), but `rex build` and `rex test` reject it — so `todo` can't slip into production builds.

## Comments

```rex
-- A comment goes to the end of the line
```

## Where the grammar needs help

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

`rex fmt src` puts all files into one layout, and so does formatting in the editor. It breaks lines of more than 100 characters, joins none, and has no options. [The rules](formatter-spec.md) come with examples.

The body of a `when` is always on the next line, and that of a `then` or `else` if the `if` has several lines:

```rex
countdown n =
    if n == 0 then
        []
    else
        n :: countdown (n - 1)

countdown 3     -- [3, 2, 1]
```

## Type safety

The goal is that a program that compiles does not fail while it runs.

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

What can still fail at runtime (each prints one line, which also says where if that is in your own code, such as `error: division by zero (line 3)`, and a program ends with exit code 1):

- **`error`** — stops what is running, with a text of your own
- **`todo`** — development placeholder. The compiler warns, and `rex build` and `rex test` reject it
- **Division by zero** — `x / 0` (value-dependent, inherently runtime). Use `try` from `Std:Result` to recover:

```rex
import Std:Result (try, Ok, Err, DivisionByZero, ModuloByZero)

divide a b =
    match try (\_ -> a / b)
        when Ok n ->
            n
        when Err DivisionByZero ->
            0
        when Err ModuloByZero ->
            0

divide 10 0     -- 0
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
| `Std:Map` | AVL tree sorted map: `insert`, `lookup`, `remove`, `member`, `update`, `upsert` (update or add), `size`, `isEmpty`, `filter`, `map`, `foldl`, `foldr`, `fromList`, `toList`, `singleton`, `keys`, `values` |
| `Std:Set` | Values without duplicates, sorted: `fromList`, `toList`, `insert`, `remove`, `member`, `union`, `intersect`, `difference`, `isSubset`, `size`, `isEmpty`, `map`, `filter`, `partition`, `foldl`, `foldr`, `any`, `all`, `findMin`, `findMax`, `empty`, `singleton`. As JSON, it is an array |
| `Std:Maybe` | `Maybe`, `Just`, `Nothing`, `isNothing`, `isSome`, `fromMaybe`, `map`, `andThen`, `withDefault`, `filter`, `orElse` |
| `Std:Result` | `Ok`/`Err`, `map`, `mapErr`, `andThen`, `withDefault`, `isOk`, `isErr`, `try` (catch div/mod by zero), `RuntimeError` ADT |
| `Std:Convert` | `toResult` (Maybe→Result), `toMaybe` (Result→Maybe), `fromMaybe` (Maybe→Result) |
| `Std:Json` | `parse` (String → Result Json String, where the error says line and column, and objects keep their order), `stringify` (Json → String), `encodeNull`, `encodeBool`, `encodeNum`, `encodeStr`, `encodeArr`, `encodeObj`, `getField`; the trait `Encode`, which every type has, and `encodeString`; `type Json = JNull \| JBool Bool \| JStr String \| JNum Float \| JArr [Json] \| JObj [(String, Json)]` |
| `Std:Json.Decode` | Elm-style decoder combinators: `decodeString`, `field`, `at`, `index`, `string`, `int`, `float`, `bool`, `null`, `list`, `dict`, `map`, `map2`, `decode`, `with`, `andThen`, `oneOf`, `maybe`, `succeed`, `fail`; structured `DecodeError` record with path tracking; `errorToString`; the trait `Decode` with `decoder`, which every type has |
| `Std:String` | `length`, `toUpper`, `toLower`, `trim`, `split`, `join`, `toString`, `contains`, `startsWith`, `endsWith`, `isEmpty`, `charAt`, `substring`, `indexOf`, `replace`, `take`, `drop`, `repeat`, `padLeft`, `padRight`, `words`, `lines`, `charCode`, `fromCharCode`, `parseInt`, `parseFloat`, `dedent` |
| `Std:Math` | `fromInt`, `toFloat`, `abs`, `min`, `max`, `pow`, `sqrt`, trig, `log`, `exp`, `pi`, `e`, `clamp`, `degrees`, `radians`, `logBase` |
| `Std:IO` | `print`, `println` (both give `()`); only native: `readLine` (returns `Maybe`, `Nothing` at the end of the input), `fileExists`, and `readFile`, `writeFile`, `appendFile`, `listDir` (return `Result`) |
| `Std:Env` | `getEnv` (returns `Maybe`), `getEnvOr` — only native |
| `Std:Process` | `spawn`, `send`, `receive`, `receiveTimeout`, `call`, `tryCall`, `monitor` — actor-model concurrency with typed messages ([rules](actors-spec.md)) |
| `Std:Parallel` | `pmap`, `pmapN`, `numCPU` — parallel map over lists using actors; bounded parallelism via chunking |
| `Std:Stream` | Lazy streams: `fromList`, `repeat`, `iterate`, `from`, `range`, `map`, `filter`, `flatMap`, `take`, `drop`, `takeWhile`, `dropWhile`, `zip`, `zipWith`, `toList`, `foldl`, `head`, `isEmpty`, `indexedMap` — supports infinite sequences |
| `Std:Net` | TCP networking: `tcpListen`, `tcpAccept`, `tcpConnect`, `tcpRead`, `tcpWrite`, `tcpClose`, `tcpCloseListener` — opaque `Listener`/`Conn` types; all operations return `Result`; only native |
| `Std:Random` | Pure seed-based RNG (`rngMake`, `rngInt`, `rngFloat`, `rngBool`, `rngList`) and actor facade (`randomInt`, `randomFloat`, `randomBool`, `shuffle`) — xorshift32; opaque `Rng` type |
| `Std:Bitwise` | `bitAnd`, `bitOr`, `bitXor`, `bitNot`, `shiftLeft`, `shiftRight` — bitwise operations on `Int` |
| `Std:DateTime` | `now`, `fromMillis`, `fromParts`, `fromLocalParts`, `parse`, `toMillis`, `toParts`, `toLocalParts`, `format`, `formatLocal`, `weekday`, `add`, `sub`, `diff`; duration constructors `milliseconds`, `seconds`, `minutes`, `hours`, `days`; opaque `Instant`/`Duration` types, `DateTimeParts` record, `Weekday` ADT. `parse` gives an error for days and times that do not exist, such as 2023-02-29 |
| `Std:Http.Client` | `fetch`, `getJson`, `postJson`, `request`, `withHeader`, `withBody`, `withJson`, `withTimeout`, `readJson`, `getHeader`, `errorText`; `Request`/`Response` records, `HttpError`. See [Asking HTTP servers](#asking-http-servers) |
| `Std:Http.Server` | `serve` — HTTP server with pattern matching on `(method, segments path)` for routing; `Request`/`Response` records; response helpers. The server itself is only native |
| `Std:Js` | Browser JS FFI: `JsRef` opaque type, `jsGlobal`, `jsGet`, `jsSet`, `jsCall`, `jsNew`, `jsCallback`, `jsFrom*`/`jsTo*` conversions, `jsNull` — browser-only via target overlay |
