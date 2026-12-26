# RexLang

**Rex** is a functional language with algebraic data types, type inference and pattern matching. It compiles to Go for native programs and to JavaScript for the browser. The goal is an Elm-style guarantee: a program that compiles does not crash. [What can still fail](docs/guide.md#type-safety) is a short list.

> Twenty years of language design opinions, vibe coded into existence in days. Elm's elegance. Erlang's actors. Go's speed. No human who fully understands this codebase — only our new AI overlords.

A type-safe HTTP server in 15 lines:

```rex
import Std:IO (println)
import Std:Result (Ok, Err)
import Std:Http.Server (serve, html, json, text, segments, Request, Response)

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

Rex needs [Go](https://go.dev/dl/) 1.24 or later, also to compile your programs. Tests for the browser run on Node.js.

```bash
git clone https://github.com/maggisk/rexlang.git
cd rexlang && go install ./cmd/rex
```

## Quick start

A project is a directory with a `rex.toml`, which `rex init` creates, and the code in `src`. This is `src/Main.rex`:

```rex
import Std:IO (println)

type Shape = Circle Float | Rect Float Float

area : Shape -> Float
area shape =
    match shape
        when Circle r ->
            3.14 * r * r
        when Rect w h ->
            w * h

test "area" =
    assert (area (Rect 2.0 3.0) == 6.0)

main _ =
    let println "A circle has ${area (Circle 1.0)}"
    in 0
```

```bash
rex src/Main.rex                              # run a program
rex test                                      # run all tests of a project, or of a file or directory
rex test --target=browser                     # run them as JavaScript
rex build src/Main.rex                        # make a program that runs without rex
rex build --target=browser src/Main.rex       # make JavaScript and a page, in dist/
rex types src/Main.rex                        # show the types of all definitions
rex check                                     # check a package for all its targets
rex fmt src                                   # format files
rex lsp                                       # start the language server
rex --help                                    # all commands and options
```

An error shows the place and, if there is a likely fix, what to write. One run lists every mistake that does not follow from another one:

```text
-- NAME ERROR ── src/Main.rex:14:8 

unbound variable: lookup. There is one in Std:Map. To use it, write: import Std:Map (lookup)

    14| user = lookup 1 users
      |        ^^^^^^
```

## A short tour

[The guide](docs/guide.md) has the whole language and the standard library.

**Every value of a type is handled.** Leave out an arm of a `match`, and the error shows a value that is missing.

```rex
type Column = Todo | Doing | Done
type Card = { title : String, column : Column }

next : Card -> Card
next card =
    let
        column =
            match card.column
                when Todo ->
                    Doing
                when _ ->
                    Done
    in { card | column = column }

(next (Card "Docs" Todo)).column    -- Doing
```

**Types can be shown, compared and turned into JSON** without a line of code, in the same way natively and in a browser.

<!-- with
import Std:Result (Ok)
-->
```rex
import Std:Json (encodeString)
import Std:Json.Decode as Decode

type User = { name : String, admin : Bool }

"${User "Ann" true}"            -- "User { name = Ann, admin = true }"
User "Ann" true < User "Bob" false                  -- true
encodeString (User "Ann" true)                      -- "{\"name\": \"Ann\", \"admin\": true}"
User:decode """{"name": "Ann", "admin": true}"""    -- Ok (User "Ann" true)
```

**What can go wrong is a value.** There are no exceptions and no null. In a `let`, `<-` takes a value out of an `Ok`, and an `Err` ends the `let`.

```rex
import Std:IO (readFile, writeFile)
import Std:Result (Result, Ok)
import Std:String (toUpper, length)

shout : String -> String -> Result Int String
shout from to =
    let
        text <- readFile from
        _ <- writeFile to (toUpper text)
    in Ok (length text)
```

**Actors** run side by side and share nothing. A message has a type, and so has the answer.

```rex
import Std:Process (Pid, spawn, send, receive, call)

type Msg = Add Int | Get (Pid Int)

counter = spawn (count 0)

count : Int -> Pid Msg -> ()
count n me =
    match receive me
        when Add k ->
            count (n + k) me
        when Get reply ->
            let send reply n
            in count n me

let
    send counter (Add 2)
    send counter (Add 3)
in call counter Get     -- 5
```

**Go and JavaScript are close.** An `external` is a function of the host language in a file next to the module. See [docs/go-interop.md](docs/go-interop.md) and [docs/js-ffi-spec.md](docs/js-ffi-spec.md).

## Editors

`rex lsp` is a language server. It shows mistakes while you write, types and doc comments under the cursor, an outline of the file and other places with the same name. It goes to definitions, also in packages and the standard library, completes names, exports of a module (`List.`) and fields of a record (`model.`), and formats. It finds all uses of a name in the project, and gives something another name in all files, unless the new name would break something or mean something else.

VS Code: the extension in [editors/vscode](editors/vscode/README.md) has colours and starts the server.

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

## More

- [The guide](docs/guide.md): the language and the standard library
- [examples/](examples/README.md): small programs, one for each feature
- [docs/actors-spec.md](docs/actors-spec.md), [docs/derive-spec.md](docs/derive-spec.md): the exact rules for actors, and for JSON
- [docs/ideas.md](docs/ideas.md): what may come one day

## Working on Rex

```bash
make test                 # everything, on both targets
go test ./conformance     # programs with known results, and every example in the docs
```

`conformance/cases/` holds small programs with their expected result. What does not work yet is listed in `conformance/known_failures.txt`, which is empty right now. The suite fails when anything else fails, and also when something on the list works, so the list is always current. `CLAUDE.md` describes how the compiler is made.
