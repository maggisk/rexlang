# CLAUDE.md — RexLang

> **Keep this file current.** Update CLAUDE.md whenever architecture changes, new conventions are established, key decisions are made, or planned work is completed or added. It is the primary source of truth for working in this repo.
>
> **Also update `docs/guide.md`** whenever a feature is added: it has the whole language and the standard library. New example files go into the table in `examples/README.md`. The README is short, for somebody who has never seen Rex, and only changes when that should. Every block of code in both says what it is, and one marked `rex` is a test (`conformance/docs_test.go`).

> Work in progress: `docs/revival-plan.md`. `conformance/known_failures.txt` lists what does not work today. Where this file disagrees with the code, trust the code and fix this file.

## Project overview

RexLang is a functional language with algebraic data types and pattern matching. `rex file.rex` compiles to Go behind the scenes, builds a native binary, and runs it. Ships as a single static binary; compiling a program needs Go installed. The second compilation target is **JavaScript** (browser). Its tests need Node.js.

## Language goals

- **No runtime errors** — the type system should catch mistakes at compile time; the ideal is an Elm-style guarantee where a well-typed program cannot crash at runtime
- **Readability** — code should be easy to read and understand without knowing the language deeply; a good target for AI code generation
- **Mainstream over ML** — when a design choice comes up, prefer the convention from mainstream languages (TypeScript, Rust, Python, Go) over ML-family tradition (Haskell, OCaml, SML); RexLang is not trying to be another ML

## Repository layout

```
editors/vscode/    the VS Code extension: a TextMate grammar, and a client that starts rex lsp. Needs npm, and has its own CI job
examples/          .rex example programs (one per feature)
go.mod             module github.com/maggisk/rexlang
cmd/
  rex/             CLI: run, test, build, check, types, graph, fmt, lsp, init, install. Only arguments and output
conformance/       test suite that runs the rex command on both targets (see Testing)
docs/              guide.md (the language, for users), go-interop.md, ideas.md (what may come one day), revival-plan.md (current plan), derive-spec.md, actors-spec.md (actors and failures), let-spec.md (lines of a let), param-patterns-spec.md (patterns as parameters), platform-spec.md (`platform` declarations, `rex check` for both targets), or-patterns-spec.md (`when A | B ->`), http-client-spec.md (`Std:Http.Client`), formatter-spec.md (the layout that `rex fmt` makes), small-syntax-spec.md (fields after `)`, negative numbers in patterns, `\u{...}`, exponents, signatures in a `let`)
internal/
  symbol/          identities: Symbol and Module, one pointer for each thing in a program that has a name
  diag/            Diagnostic: errors and warnings as data; "did you mean"
  lexer/           Token + Tokenize()
  ast/             All AST node types (Expr, Pattern, TySyntax interfaces)
  parser/          Recursive-descent parser; offside rule via caseArmCol
  modules/         finds and parses the modules of a program: packages, overlays, companion files, unsaved files
  resolve/         names → symbols, by scope; imports and exports; order of definitions
  types/           TCon, Param, Scheme; Var (a type inference has not worked out yet); printing types
  typechecker/     type inference and checking; the package comment in checker.go says what each file does
  derive/          the impls of Show, Eq, Ord (tree.go), Encode and Decode (json.go) that nobody wrote, as typed trees
  core/            the typed program: what the checker makes and the IR is made from; Verify
  ir/              what the backends get: one program in A-normal form, with dictionaries, loops and constants in order. The package comment in ir.go describes it; lower.go makes it from core, verify.go checks it
  codegen/
    names.go       what things are called in the generated code
    golang.go      Go backend: IR → Go source. goexpr.go has functions and expressions, gomatch.go pattern matching
    gotypes.go     what the types and values of Rex are in Go, and where a value is converted
    goflow.go      which parameters, results, variables and fields stay an any, because they pass it on
    runtime.go     Shared Go runtime (embedded into generated code)
    goruntime/     the part of it that runs actors (actors.go), and the package who, which tells goroutines apart
    javascript.go  JS backend: IR → ES module + .html for the browser. jsexpr.go has functions, dictionaries and expressions
    jsruntime/     the JavaScript runtime: core.mjs, and actors.mjs with the scheduler. jsruntime.go puts what a program needs of it into the program
    javascript_testmode.go  what the JS backend adds for rex test --target=browser
    libcheck.go    files that `rex check` generates for packages
  compile/         the pipeline that every command uses; building Go programs (native.go, lock_unix.go), rex check (project.go)
  programtest/     for Go tests of several packages: programs that are not on disk
  callgraph/       rex graph
  formatter/       rex fmt
  lsp/             rex lsp
  manifest/        rex.toml
  stdlib/
    embed.go       //go:embed all:rexfiles; Source(name), GoCompanion(name)
    rexfiles/      .rex stdlib files + companion .go and .mjs files for builtins
```

## Development commands

All commands run from the repo root:

```bash
# build the rex CLI
go build -o rex ./cmd/rex/

# run a program (compiles to Go behind the scenes)
./rex examples/io.rex
./rex examples/actors.rex

# build a standalone binary
./rex build src/App.rex              # produces ./app
./rex build --out=server src/App.rex # produces ./server

# run the tests of a project, of a directory, or of a .rex file (no main required)
./rex test
./rex test examples/testing.rex
./rex test --only="double" examples/testing.rex
./rex test internal/stdlib/rexfiles/List.rex

# run the same tests compiled to JavaScript, under Node.js
./rex test --target=browser examples/testing.rex

# compile to JavaScript (browser target)
./rex build --target=browser src/Main.rex  # produces dist/Main.mjs + dist/index.html

# --safe: todo is an error when running a program too (build and test always reject it)
./rex --safe examples/io.rex

# show inferred types of a file
./rex types src/App.rex

# package management
./rex init                              # create rex.toml
./rex install                           # fetch all dependencies
./rex install https://github.com/u/pkg main  # add git dep
./rex install ../mylib                  # add local path dep

# run all tests on both targets (needs Node.js). CI runs this.
make test

# format
gofmt -w .
```

## Testing

`make test` builds rex and runs everything, on both targets. It is the only command CI runs. It fails when anything fails and lists what did. Its parts:

- **Test blocks, natively**: `./rex test` on `examples/`, `examples/user_modules` and the stdlib.
- **Go tests**: `go test ./...`, which includes the conformance suite.
- **Conformance suite** (`conformance/`, described in `conformance/doc.go`): `cases/` holds small programs with the expected result in a comment at the top. The suite also runs the test blocks of the stdlib and the examples in the browser target, imports and refers to every export of every stdlib module, and runs the examples in the README and the guide.

Every language feature and every fixed defect gets a conformance case. Expected results say what Rex should do, not what it does. What does not work yet is listed in `conformance/known_failures.txt` with the plan step that fixes it. The suite fails when an unlisted check fails **and** when a listed one works, so a fix includes deleting its lines. `go test -v ./conformance` shows how each listed check fails.

**The compiler checks its own work in tests**: with `REX_VERIFY=1` in the environment, `core.Verify` looks at the typed program of everything that is compiled, and `ir.Verify` at the IR. They know the rules and nothing about how the checker and the lowering work. A `Compiler error` means that one of those made something inconsistent. `ir.ProgramToString` prints IR. `make test`, the conformance suite and Go tests that use `programtest` set it; it is off in normal use, because it takes longer than checking. Anything new in the tree needs a rule there, and `verify_test.go` changes every part of a tree to see that it is noticed.

**Random programs** compare the two targets, or a target with what the test knows: `codegen/actors_test.go` (actors that wait in every kind of place, fail, or end; one group also with Go's race detector), `codegen/typed_test.go` (values of all types in all places, for conversions in the Go code; `REX_SEEDS=1000-1500` tries other programs), `evidence_test.go` (traits), `loops_test.go`, `derive_test.go`, `derive_json_test.go` (JSON of random types, also with other forms of it and with mistakes). A new kind of value or expression belongs into the first one.

**The standard library is the same on both targets.** `conformance/library_test.go` calls every export with random arguments, which it makes from the types, and once with 100,000 elements for each parameter that can have so many. The arguments of a call have to do with each other: a text is a part of an earlier one, and a key is in the Map. If nearly all calls of an export give the same, the test says so, because then it compares next to nothing. The calls of an export depend on its name and the seed only, so a new one does not change the others. A new export is called without a change there, unless its type is new or only certain texts make sense for it (`thatFits`). `json_test.go` has random documents, and `datetime_test.go` random times. What a browser cannot have is in `nativeOnly` (`stdlib_test.go`), and nothing else may be missing there. Before a function gets a JavaScript version: can it be Rex code for both targets that is as fast? If not, both host versions have the same rules, written in the doc comment of the external.

`rex test --target=browser` compiles `test` blocks to JavaScript and runs them under Node.js, with the same output, `--only` support and exit codes as the native runner. A wait for an answer that cannot come is a failure of the test, and a module that does not load is one of the run. A test that can reach an external which the target does not have is skipped and says so, natively too. Files that need a DOM are out of scope. Naming an overlay file (`Foo.browser.rex`) selects its target.

## Architecture notes

- **Pipeline**: `internal/compile` runs it for every command, the language server included: `modules.Load()` (source → `lexer` → `parser`, for every module once) → `resolve.Resolve()` (names → symbols) → `typechecker.Check()` (→ typed program) → `core.Specialize()` → `ir.Lower()` → `ir.Shake()` → `codegen.EmitGo()` or `EmitJS()` → `go build`. `compile.Purpose` says what a file is compiled for. Errors are `*diag.Diagnostic`, with the file, the source line and the exact place, or `diag.Errors` if there are several; `cmd/rex/report.go` is the only place that prints them.
- **Modules** (`internal/modules`): a module is a package and a path. `import Html` is a module of the package that the file is in, `import pkg:Html` one of a dependency in that package's own `rex.toml`, or of the package itself by its own name, or `Std`. A project is found from the entry file upwards, then from the current directory. A file outside of `src/` can use the packages of the project, but no modules by bare name. A file in `stdlib/rexfiles/` is the module of the standard library that it contains, and then the others come from the same directory. `rex.local.toml` of the project counts for all packages. Two sources for one package are an error. Imports in tests only count for entry modules and are loaded last, so a test can import a module that imports the tested one.
- **Where an error is** (`internal/diag`): `Diagnostic.Line` is the line that is shown, and `At` the piece of the source that is wrong. `diag.At(err, line, span)` adds a place to an error on its way out, and only the first one counts, so `checker.check`, `checker.pattern` and `resolver.expr` do that once for everything in them. Whatever is reported later, such as a requirement, keeps the place next to its line (`at`). `Marked` says which characters of the line to underline; without a place it looks for a name that the message has in single quotes. Messages do not repeat the line or column. `marks:` in a conformance case checks it, and `compile/errors_test.go` has a case for most kinds of errors.
- **Several errors in one run**: every phase goes on after an error with what does not depend on it. The parser cuts the file at the starts of declarations (`startsDeclaration`: a keyword or a definition in the first column) and parses each on its own, so that a missing bracket is reported there and not in the next one. The loader and the resolver collect errors (`resolver.report`). The checker goes on with the other groups of definitions and other modules (`checker.fail`), and leaves out what uses something of which the type is not known because of an error (`checker.skipped`): a definition with a signature is always known. A phase only starts if the one before found nothing in the modules that it needs. `rex` prints at most 10 (`mostErrors`).
- **Language server** (`internal/lsp`): a change checks all open files again, which takes milliseconds, so requests only look something up in `file.result`. An error in an imported module stands at the import that leads there. The resolver notes every place that names something, for entry modules only (`Module.Mentions` in `resolve/mentions.go`): anything new that has a name needs a `mention`. The checker keeps the types of local names and the places of fields (`typechecker/editor.go`), also if there are errors. While somebody writes, the file rarely parses, so completion and the outline use the last version in which the names at top level were known (`file.good`). The standard library is inside of the binary, so go to definition writes it to the cache directory of the user, in a folder that `modules` takes for the standard library. What an editor counts is UTF-16 (`units`, `characters`). A failure inside of a request is logged and answered, and does not end the server.
- **All uses, and another name** (`internal/lsp/project.go`): both check the whole project again, for each of its targets (`compile.CheckAll`). A place in the source is the same in both programs, so places connect them: two things that share a place need the same name there, as the two definitions of a `platform` declaration do. `named.thing` says what counts as one thing: a type and its constructor of the same name do. `rename` only answers if nothing in the project is wrong. Then it checks the project with the new name, and refuses if there is a mistake or if any name means something else than before (`differs`). So nothing there knows the rules of scopes. For this every place of a name has to be noted (a `mention`, `FieldsNamed` or `MethodsNamed`), also of a declaration (`NameAt` in the syntax tree). `TestRenameEverything` renames everything in the examples, and in the directories in `REX_RENAME`: a name that is refused there has a place that nobody noted. What rex cannot change are companion files, so an external keeps its name, and a type, constructor or field that such a file mentions gives a warning.
- **Colours in editors** (`editors/vscode/syntaxes/rex.tmLanguage.json`, written by hand): the grammar knows lines and indentation, and no types. `npm test` there compares it with the lexer for every Rex file in the repository, so a new token, keyword or form of a literal needs a change in both. `test/names.test.js` has what only the grammar knows: which name is a type, a constructor, a definition.
- **Formatter** (`internal/formatter`, rules in `docs/formatter-spec.md`): it prints the tokens of the file (`printer.go`, `source.go`), and the syntax tree only says what belongs together and where a line can end (`layout.go`). So a string, a number, a comment or a parenthesis cannot get lost. A `part` is an expression with its tokens and the parentheses around it, which the tree does not have. `isFlat` asks whether something is on one line in the source, because lines are broken and never joined. Every declaration is parsed again (`tryDeclaration`): if it became another program or the printer does not understand it (`noLayout`), it keeps its layout. That is a mistake in the formatter, and the tests fail if it happens to any file. New syntax needs a rule in `layout.go`: `TestAllFiles` and `TestRandomLineBreaks` find it in the conformance cases, and take other directories in `REX_FORMAT`.
- **Overlays**: `Foo.browser.rex` or `Foo.native.rex` adds declarations to `Foo.rex`, or is the whole module if that does not exist. Such a file picks the target of a command, and `--target` for another one is an error (`fileFor` in `cmd/rex/main.go`). Programs only run natively, and the error for others says how to build them. Line numbers in the syntax tree run on through both files, so one number says the file and the line: `Module.Report` and `Module.Locate` translate them.
- **Platform declarations** (rules in `docs/platform-spec.md`): `platform name : Type` in `Foo.rex` says what the files for each target define (`ast.PlatformDecl`). `platform` is no keyword: only at the top level, before a name and a colon. `resolve/platform.go` checks that the file for the target defines the name, that `export` is only at the declaration, and that its type means the same on both targets: `follow` goes from each name in it to the definition, through imports, exports and aliases of other modules, and nothing on the way can be in a file for one target. A declared type that has a different type inside is not looked into. The symbol is the one of the definition, so nothing after the checker knows of declarations. The checker gives the name the declared type whatever the definition could have, and compares a signature or an `external` of the definition with it (`types.SameScheme`). Only the target that is compiled is checked.
- **Commands** (`cmd/rex/main.go`): each is a word, `rex <command> [options] <files>`, and `rex <file>` runs a program. What they were called before (`--test`, `--types`, `--graph`, `--compile`, `--compile-go`) still works for scripts (`before`), but nothing mentions it. `rex test` with a directory, or without files for `src`, takes the modules that exist for the target and have tests. If one of these cannot be compiled only because it needs what the other target has (`Diagnostic.NotHere`), it is left out with a note.
- **`rex check`** (`cmd/rex/check.go`) checks native and then the browser, goes on after an error, and starts each line with the target. `targets` in `[package]` of `rex.toml` says which ones (`manifest.Read` checks the list; nobody looks at that of a dependency). With `--target` it checks one, without the prefix. If only one of two fails, and because of something that does not exist there (`Diagnostic.NotHere`), the last line mentions that setting. An external that a platform declaration promises is an error without its companion function (`Project.promised`), and others that only the other target has are listed. A target that no module is for is no error. Files for Go or JavaScript are only written if `src` has companion files in it that somebody wrote (`companionDirs` in `compile/project.go`).
- **Typed program** (`internal/core`): the checker builds a tree in which every expression has its final type (`types.TCon` and `*types.Param`, nothing that inference left) and its place in the source (`diag.Span`). `rex types`, `rex graph` and the backends read it, and nothing after the checker works out a type. The package comment of `core.go` says what is desugared. A binding lists its type parameters and constraints in a fixed order, and every mention has one type and one piece of **evidence** for each: `ByImpl` (an impl, with evidence for what it needs), `Given` (a constraint of an enclosing binding, impl or method), `Number` (`Num Int`, `Num Float`) or `NoValue`. `core.Binding.String` prints a binding with all of that, and `typechecker/tree_test.go` has examples.
- **How the tree becomes final** (`typechecker/finish.go`): while a module is checked, a mention only notes what the type parameters stand for. At the end of the module all types and constraints are known, and one walk replaces variables and works out the evidence from the types. Definitions without signatures that use each other share variables while they are inferred, but each gets type parameters of its own.
- **Local definitions become specific** (`core/specialize.go`): before the lowering, a type parameter of a local definition goes away if all mentions of it say the same type. So a loop like `let rec go acc xs = ... acc + x ...` that is used for Ints has no dictionary. Nothing is copied: what is used with several types stays general, and so does what is worked out for each use. What a program does must not depend on this: where `<` was for any type and is for `Float` now, it keeps saying what `compare` says about NaN (`core.Binary.NaNLast`). `rex types` and errors come from the tree before that.
- **Order of constants** (`typechecker/order.go`): in `core.Module.Steps` every definition comes after those that it mentions, and a constant after all constants that it needs, also through functions and through the impls that evidence refers to. A constant that needs itself that way is an error like one that mentions itself. The IR has them in the same order, `ir.Verify` checks it, and both backends evaluate them in it: Go assigns them in `rexInit`, because its own order would not know what a dictionary leads to. The parts of an expression are evaluated from left to right, which only `conformance/cases/data/evaluation-order-of-parts.rex` checks.
- **Places**: every expression and pattern has a `diag.Span`, inside of that of the whole. The comment in `core/expr.go` has the conventions.
- **What nothing decides** becomes `symbol.Never`, a type without values that no program can name; messages and `rex types` show it as `_`. A number becomes an `Int`. If evidence for `Never` is needed, as in `show []`, that is fine if every method of the trait first takes a value of the type, because then none can run. Otherwise it matters which impl it is, and it is an error (`whichImpl`). So `write []` is one for a trait that also has `read : String -> a`.
- **Names** (`internal/resolve`): every name in the syntax tree gets a `*symbol.Symbol`. Same thing, same pointer. No part of the compiler after this compares names, and none should start to: names are only for messages. Scopes from outside to inside: built-in things and the Prelude; the module (its imports and top level together: two things with one name there are an error); a test; local names. Values, types and traits are separate. The package comment in `resolve.go` has the details.
- **Build output**: every version of every program has its own folder `.cache/rex-build/<module>-<hash>/`, next to `rex.toml` or in cwd. The hash covers all generated files, so an unchanged program is not built again. Folders are created elsewhere and renamed, so any number of commands can run at once. The 40 builds that were used last are kept. A command holds a lock on a build while its program runs (`lockBuild`), because macOS kills a new program whose file moves while it starts. If `go build` fails, the source stays in `<module>-<hash>-failed/`, and the error says who has to change something (`explain` in `compile/native.go`): the author of a companion file that does not compile or does not have the type that an external asks for, or this compiler, if Go names a line of the code that it made. Everything else that can fail (Go is too old, the disk is full, a wrong `GOFLAGS`) is about nobody's code, and the error is all that Go says.
- **Generated names** (`codegen/names.go`): a definition is `rex_<pkg>__<Module>__<name>` in Go and `Module$name` in JavaScript, and a local variable ends with a number (`count_3`). Neither can be a keyword, a function of the runtime or each other's name. The functions of impls are `rexImpl_<Trait>_<Type>_<method>` in Go and `$impl_...` in JavaScript, and the dictionaries of an impl `rexDict_<Trait>_<Type>` and `$dict_...`. Everything at package level in Go that Rex adds starts with `rex`, `Rex`, `Std_` or `Tuple`, also the imports of the runtime and of the stdlib's companion files (`rexfmt "fmt"`), because other companion files are in the same package and can use all other names (`goname_test.go`). What these need of Go itself, such as `len`, a companion file cannot declare: `namesOfGo` lists it, and the compiler and `rex check` say so. Types are `Rex_<pkg>__<Module>__<Type>`, except in modules with a companion file, the Prelude, `Std:Maybe` and `Std:Result`: companion files know those as `Rex_<Type>`. Values in JavaScript do not say which type they have. The same program always gives the same code.
- **Top-level restriction**: only declarations allowed at top level (bare bindings `name params = body`, `let`, `type`, `trait`, `impl`, `import`, `export`, `test`, type annotations). Bare expressions are rejected.
- **Top-level bindings**: bare `name params = body` at top level (no `let` needed). `isToplevelBinding` detects a lowercase name with parameters and `=` with the same `leftSide` that a `let` uses, and the parser produces `Let{Recursive: true}`. All top-level `let` bindings also auto-set `Recursive: true`. The order of declarations does not matter. The checker groups definitions by what they really use (`groupDefinitions`, strongly connected components) and checks impls after them. A constant that is defined through itself, even inside a function, is an error that names the cycle (`checkCycles`); functions can use each other freely. `resolve.Module.Order` sorts definitions by dependency for the backends and puts those that use each other in one group. A top-level `let (a, b) = e` is split by the parser into `0pattern1 = e` and one binding per name; no name in the source starts with a digit, and `Let.Pattern` says what to call it in errors. `let`/`let rec` remain for expression-level bindings only.
- **`main` entry point**: programs run with `./rex file.rex` must define `main args = ...`, where `main : List String -> Int`. It does not have to be exported. `args` has the command-line arguments, which is all that comes after the file, whatever it looks like (`readArgs` in `cmd/rex/main.go`), and is empty in a browser. The return value is the process exit code. Commands that make a program require `main`, and it has to be defined in the entry file. `rex test` mode does not require it.
- **Language**: Go 1.24+. Single binary, Go is the only dependency.
- **Type inference**: Hindley-Milner with mutable type variables (`*types.Var`) that know the level of the definition they belong to, so nothing copies or searches an environment; checking time is linear in program size, guarded by `size_test.go`. `check(expr, expected)` takes the expected type inwards, `infer(expr)` asks for it. `expected.why` says where a type comes from, for the error message. Type errors are fatal. `Warning`s are not, except `todo` (`Warning.Todo`) in build, test and compile.
- **Type parameters** are `*types.Param`, with an identity like symbols: one belongs to exactly one definition, impl, method, external or type, whether a signature names it or inference found it. So a `types.Constraint{Trait, Param}` is the same one everywhere in the program.
- **Signatures are checked**: the body is checked against the signature with its type parameters fixed (`Var.Rigid`). What the body needs of them (`Ord a`) has to be in the signature; the error shows the corrected one. A signature without a definition is an error.
- **Traits live on type variables**: `Var.Traits` lists what a variable must satisfy; `require` checks it once the type is known. This is why a local definition cannot lose a constraint on a variable of the outer one.
- **What impls need is settled last** (`requirements.go`): types only depend on the heads of impls, never on their bodies. So while types are inferred, what an impl of the module needs of its type arguments is only written down as a `requirement`, and so is what a use of an unsigned definition passes on. At the end of the module `solveRequirements` follows these until nothing is added (least fixed point), then missing impls, incomplete signatures and the constraints of unsigned definitions are known. The result does not depend on any order. `requirements_test.go` compares it with random programs.
- **Num**: built-in trait of `Int` and `Float`, for `+ - * /` and unary minus. An integer literal is always `Int`, so a function for all numbers writes constants as `fromInt 0` (Std:Math, a method of `Num` in all but name). `%` is `Int` only. A number that nothing decides becomes an `Int` at the end of the top-level definition (`finishNumbers`). Where the type is a type parameter, as in `double x = x + x`, the operation comes from a dictionary of `Num`, which each backend has in its runtime (`rexNum`, `$intNum`). Go works out arithmetic with constants in its own way, without -0.0 and infinity, so a literal goes through `rexNumber` where that matters. In JavaScript an `Int` can be -0, so what makes a `Float` of one adds 0 (`toFloat`, `fromInt`, `jsFromInt`).
- **Record fields**: if several records have a field and the type of the record is not known yet, the question waits (`fieldUse`) until the rest of the definition has been seen. Only then it is ambiguous.
- **Constants and constraints**: a definition without parameters can keep a constraint, as in `least : Ord a => [a]` or `describe = pretty 1`. Then there is no one value: it is worked out for each use, with the impls of that use and with everything that it does (`core.Binding.PerUse`). Without a signature that only happens if working it out does nothing: a value, or a call of a definition, constructor or method that lacks arguments (`doesNothing`). A method that lacks some still counts as doing something if a known impl does not wait for them (`findEarly`). Everything else has one type, which its uses decide, so `greet = let name = readLine "? " in \x -> ...` reads one name, although it is a function (`keepOneType`). `values.go` has the rule. A constant or a method without parameters that starts actors when it is evaluated is never worked out for each use: the first gets one type, or an error if a signature asks for more, and the second is an error. `renderAll = pmap f` in an impl is fine, since `pmap` lacks an argument. In the IR, such a constant is a function without parameters that gets dictionaries.
- **If only an impl of the same module shows that a constant needs a trait**, its module is checked a second time, with the needs of its impls known from the first (`errCheckAgain`). So it makes no difference in which module an impl is, or whether it is derived. While tests are checked, all impls in the source are known, and what a derived one needs is worked out when something asks for it (`settle`).
- **Advice that was tried out** (`advice.go`): a constant that has one type, or a type that only a test decides, shows up as an error at a use. The checker then checks the module again with the change that it is going to suggest, and only suggests it if the error is gone. This way the message names the right constant and shows the whole signature. The number of tries is limited (`mostTries`), and they have a program of their own, so nothing of them gets into the result.
- **Derived impls** (`typechecker/derive.go`, package `derive`; rules in `docs/derive-spec.md`): every declared type and tuple has impls of `Show`, `Eq`, `Ord`, `Encode` and `Decode` that nobody wrote, if that is possible. External types only have `Show`, and a type with an `Eq` in the source has no derived `Ord` (`ownEq`). `checker.instance` is the only way to look up an impl: it returns the one in the source, or makes the head of a derived one. What that needs is found by `solveRequirements` like everything else, with one requirement for each argument of each constructor (`requirement.of`). That also finds the types that cannot have one because of something in their values (`requirementSolver.impossible`), so whether there is one is only known at the end of the module. The body is made when evidence refers to it, as an ordinary `core.Impl` at the end of the module that it belongs to, which can be one that was checked long before. That is the module of the type or that of the trait, whichever is checked later (`homeOf`; `core.Verify` has the rule too): `Encode Maybe` belongs to `Std:Json`, because `Std:Maybe` comes before it. Tuples belong to the module of the trait. What nothing uses does not exist. A function has no impl, except for one of `Show` that only evidence in derived impls refers to (`shownFunction`). In a derived impl the call for an argument of the type itself comes last where that is possible, and `show` of such a type collects texts first, so long values take no stack. For types with many constructors, `eq` and `compare` ask for the number of a value's constructor (`core.Position`, `core.SameCtor`), which only derived impls can.
- **JSON of every type** (`derive/json.go`): a derived `encode` makes a `Json`, and a derived `decoder` is `Decoder \json -> Ok T |> part "x" json |> ...`, with functions that `Std:Json.Decode` has for this and does not export (`part`, `optionalPart`, `element`, `exactly`, `tagOf`, `noneOf`). What the compiler needs of these modules is in `resolve.Program.Json`. `T:decode` is no method, but `decodeString T:decoder` (`methodOf`), unless somebody wrote a trait with a method of that name and an impl for `T`. A module or test that writes `T:decode` or `T:decoder` gets `Std:Json.Decode` as if it imported that without names (`Module.DecodeImport`). `decoder` has no arguments, so it is worked out for each use, and an impl in which that is certain to need the same method again is an error (`typechecker/ends.go`). What is in a function, in one branch only, or in a method that lacks arguments (`show = showWith show`) does not count.
- **Stack of decoders in JavaScript**: a value of 500 levels has to work with the usual stack of about 1 MB, so there are 1900 bytes for each level. A function takes 8 bytes for every `const` in it, also for those in branches that do not run. So derived coders of types with many fields or constructors are spread over function values (`apart`, `chooses`), and a function value for more than 32 arguments is made by `$oneByOne` and not written as nested code, which takes stack to read. `TestJSONOfLargeTypes` and the case `derive/json-limits` have the limits. Measure before changing the functions that a decoder consists of.
- **Who can decode an opaque type** (`closed` in `typechecker/derive.go`): only its module, because the derived decoder makes values that nobody checked, unless it has an impl that somebody wrote. This is looked at where evidence is made for a module, and follows derived impls of every trait to what they contain, and to what written impls need of that (`impl Show (Parsed a)` can need `Decode a`). So it counts who chooses the type, and not which function runs the decoder.
- **A match is complete**: the checker rejects others, derived impls only contain such, and `ir.Verify` checks it (`covers`). So the backends do not test the last arm: it fits if no other does.
- **An impl of a trait that is derived stands in the module of its type**, because that module could already use the derived one. For other traits, it can also be in the module of the trait.
- **Comparing**: `==` and `!=` need `Eq`, `<`, `>`, `<=` and `>=` need `Ord`, always those of the Prelude (`traitOfOperator`). `core.Binary.Evidence` has the impl. The lowering makes a call of `eq` or `compare` of it, except for `Int`, `Float`, `String` and, for `==`, `Bool`, which the backends compare directly (`core.ComparesDirectly`). The impls for these types are written with the operators. `compare` on a `Float` puts NaN last and says that it equals itself, unlike the operators.
- **Actors have one message type**: `cell = spawn ...` must not become `Pid (Cell a)` for every `a`. If evaluating an expression can create an actor, type variables that its value accepts something of are not generalized. Those that it only hands out are, so a constant `view : Html msg` stays general. A name can do so if its definition mentions one that can, directly or through other names and impls; its own type does not matter. A constant that keeps a constraint can do so wherever it is mentioned, with an impl that its own module did not know. Where there is no code to look at, the type decides: an external counts if anything it hands out, as its result or to a function that it got, accepts something of a type variable (so `spawn` and `call` count, `send` and `receive` do not), and so does a trait method, whose impl can be written later. For this to be right, an impl that starts an actor before the method has all its arguments is an error, also if the method has no parameters: `cell = spawn ...` in an impl would start one for each mention. Values of a type with an unused parameter (`type Ref a = Ref Int`) count as accepting it. `cells.go` has the rule and the argument why it is enough: read it before changing either. `cells_test.go` tries random ways to get an actor to two users.
- **Go codegen** (`gotypes.go` has the rules): values have real types wherever the program says what they are: `int64`, `float64`, `string`, `bool`, `*RexList`, `Tuple2`, and the types that the program declares. `any` stands for type parameters, `()` (always nil) and external types. The Go type only depends on the outside of a Rex type, so there are no conversions inside of values: a value is put into an `any` or taken out of one (`goValue.as`) where a declaration has a type parameter, and at the edges of function values. Types of modules with a companion file, the Prelude, `Std:Maybe` and `Std:Result` have the documented form with fields of type `any`. Others are made to be fast: pointers to structs with typed fields, and numbers if no constructor has arguments. Putting a value into an `any` allocates memory, so what comes out of one goes into the next one as the same `any`: there is a variable `x_any` next to `x` (`goGen.define`), and parameters, results, variables and fields that only pass such values on stay an `any` (`goflow.go`). `TestGoCode` shows what it looks like. A product of Floats is written `float64(a * b)`, because Go may otherwise add to it without rounding it first. A long literal list of literals and constructors is data of the Go program and no code, which Go would take very long to compile. A known function takes all its arguments at once; a function that is used as a value is a `func(any) any` for each argument.
- **External builtins**: `external name : Type` in .rex files declares Go-implemented functions. `external type Name a b` declares a type whose values only host code understands (`Pid`, `Listener`, `Conn`, `JsRef`). Companion `.go` and `.mjs` files next to the module provide the implementations, in the stdlib, in packages and in the project itself. An external without a Go function is an error at the external that shows the function to write (`compile/externals.go`). In Go the function is called `<pkg>_<Module>_<name>` (e.g., `Std_String_length`), and a small function in `externals.go` calls it: it makes a Maybe of a pointer, a Result of an error, and `()` of whatever an external with that result returns. It also notes that this goroutine is in host code (`rexEnterHost`), where nothing is an actor: for an external of the standard library if an argument can hold a function, and for all others if any of them can get something that wakes an actor. `rex__apply` does that too, so only companion files call it. The JS backend implements some externals itself: `jsStdlib` in `javascript.go`.
- **What a target does not have** (`compile/available.go`): a program that can reach an external without a version for its target, after `Shake`, does not compile. The error names the external and the target, and stands at the last definition that somebody wrote in the user's own package on the shortest way there (`ir.Way`). A test that can reach one becomes a `DTest` with `Skip`. `IsInJSRuntime` and `JSExportNames` (`codegen/jscode.go`, a tokenizer for JavaScript, which says yes where only a parser could tell) say what a browser has; natively only an external with a `.mjs` file that has it counts as one of the other target, and any other without a Go function is an error at the external. `rex check` lists the externals of the other target, and one that no target has is an error. `nativeOnly` in `conformance/stdlib_test.go` is the list of what the standard library does not have in a browser.
- **Tail calls** (`ir/loops.go`): functions that end in calls of themselves or of each other become one loop, at top level, in impls and locally, so they use no stack. That includes calls at the end of `match`, `if`, `let`, `&&` and `||`. A local function that is only called at the end of the function around it is a part of that one and not a closure (`FuncGroup.Joined`), so it can be a loop in it, or go back to its start. One that is also used as a value and goes back to its start exists twice, as a part and as a closure (`copy.go`). In three copies nothing is copied again (`mostCopies`), so that the code stays small. `ir.Verify` checks that the tail calls of known functions form no other circles. A circle through a method of a dictionary or through a function value, also a partial application, uses stack, except in JavaScript code that may wait for a message.
- **Failures** (`docs/actors-spec.md`): what stops a program, an actor, a request or a test is one line on stderr, the same on both targets. In Go it is a panic with a `*rexFailure` (`rex_fail`), in JavaScript an error with `isRexFailure` (`$fail`). Everything else that is thrown comes from a companion file and keeps its stack trace. Division checks for zero itself on both targets (`rexDiv`, `$div`), also in the dictionaries of `Num`, because `Result.try` has to tell division from modulo (`byZero`). `error`, `todo`, `/` and `%` say where they are: the lowering puts that into the IR (`lowerer.place`, `Callee.At`, `CBinop.At`), as "" for code of the standard library, and the runtime keeps it apart from the text (`at`), so that a companion file that catches the failure does not get it. `fails:` and `logs:` in a conformance case are exact.
- **Actors** follow `docs/actors-spec.md` on both targets. In Go an actor is a goroutine, and a mailbox a slice under a lock (`goruntime/actors.go`). `receive` checks that the actor itself runs it: package `who` gives each goroutine a number, with two instructions of assembly. `rexAwake` counts exactly who can do something: `main`, the actors and HTTP handlers, without those that wait for a message and have no timeout. Who gets it to 0 tells `main`, which then fails (rule 14). Anything in the standard library that runs code of Rex in a goroutine of its own has to count there. A companion file could wake somebody at any time, so in a program in which one gets something to do that with (`canWake` in `golang.go`), `main` just waits.
- **What may wait for a message** (`ir/waiting.go`) is worked out for JavaScript only, after `Shake`. The result is in the types of the IR: `a ~> b` (`symbol.WaitingFun`) is a function that may wait, and `Waits` says it for calls, functions, constants and tests. It follows functions through arguments, lists, messages and results. A field of a constructor, a method of a trait and a constant have one answer for the whole program. What a companion file outside of the standard library gives back can hold a function that waits, also in the fields of a declared type. And every function in what stands for a type parameter of one of its externals may wait and may get functions that do, because such a file can keep it. A function at top level that takes functions, such as `map`, can exist twice, a quiet version and a waiting one (`CopyOf`). `ir.Verify` checks the arrows like types: a waiting function never goes where a quiet one is expected, and what calls one says so itself. In JavaScript what waits is a generator, everything else a plain function, and a function value that waits is a plain function with its generator as the property `$gen` (`$fn`). A generator yields another one to call it, and nothing to wait. The scheduler keeps the stack, so recursion in such code uses none.
- **Type aliases**: `type alias Name = String` — transparent alias, fully interchangeable at the type level. Parametric: `type alias Pair a b = (a, b)`. Aliases are replaced when the syntax of a type is resolved (`TypeInfo.Alias`). The `alias` keyword after `type` unambiguously distinguishes aliases from ADTs (no heuristic needed). No runtime effect.
- **ADTs**: `type Foo = A | B Int` registers constructors; `type Foo a = …` for parametric ADTs. Every type name has to exist and have the right number of arguments, and type variables have to be listed on the left. Two modules can have a type with the same name, and a type or trait can be called like a built-in one or one of the Prelude, which it then hides in its module. `types.TCon` holds the symbol. `types.Printer` prints types for the reader of a module: it adds the module when two types in a message share a name, or when the name means something else in that module. Use it for every type, trait and constructor in a message. Code that a message tells somebody to write comes from `types.Code`, which only uses names that work in that module and lists the imports that they need. `suggest_test.go` pastes each kind of suggestion into a program and checks it, so add new kinds there.
- **Records**: `type Person = { name : String, age : Int }` — nominal record types tied to `type` declarations. Construction: `Person { name = "Alice", age = 30 }` or positional: `Person "Alice" 30`. The type name is a positional constructor function that supports currying and can be passed as a higher-order function (e.g., `map2 Person ...`). Field access: `p.name` (chained: `p.addr.city`, and `(f x).name` with the `.` directly after the `)`; lowercase `.` produces `FieldAccess`; uppercase `.` produces `DotAccess` for modules). Update: `{ alice | name = "Bob" }` — creates a new record with changed fields. Nested dot-path updates: `{ model | user.name = "Alice" }` — recursively clones and updates nested records. Pattern matching: `Person { name = n, age = a }` (partial patterns OK). Parametric records: `type Pair a b = { fst : a, snd : b }`. If nothing says which record a value is, the field decides, among the record types that have a name in the module (`recordsWith`). Fields of a value with a known type work without importing the type. A record is a `TypeInfo` with one `Ctor` that has `Fields`.
- **Let-block** (`parser/let.go`, rules in `docs/let-spec.md`): `let` on its own line followed by indented lines, terminated by `in`. A line is a definition (`ast.Let`, `ast.LetPat`), the signature of one, `x <- e` (`ast.Bind`) or an expression that only does something (`ast.Do`), and the rest of the block is its `InExpr`. All lines start in one column, and what is further to the right belongs to the line above. `leftSide` looks ahead for `=` or `<-` behind a name with parameters or a pattern, up to the end of the line's left side, and everything else is an expression. `-1` begins a line of its own (`negativeAtStartOfLine`), but not in brackets that the line has opened. `and` is only for `let rec ... and ...` mutual recursion.
- **Signatures in a `let`** (rules in `docs/small-syntax-spec.md`, section 5): a line `name : Type` belongs to the definition in the next line (`parseLocalSignature` makes sure that there is one), and is `Signature` of `ast.Let` or `ast.LetRecBinding`. `checkAgainst` in `typechecker/define.go` checks one at top level and one in a `let` in the same way. `checker.around` has the type variables of the signatures around a place, and those of the impl (not those of the method, which stand in the trait). `anyVariable` looks there first, so a name in a local signature means the variable (`Var.Rigid`) of the outer one, and only the others become type parameters. Definitions in a `let rec` that have a signature are known from the start, so they can use themselves with other types. What they can create (`cells.go`) has to be known before they are checked too (`cellsIn`).
- **Patterns as parameters** (`parser/params.go`, rules in `docs/param-patterns-spec.md`): a parameter is a name, `_`, `()` or a pattern in parentheses, in lambdas, definitions, `let rec` and methods. `parseParams` reads them for all of these. Each one is an `ast.Fun`, whose `Pat` has the pattern, so a function has as many of them as parameters, whatever they are. The symbol for the whole argument has no place in the source (`Sym.At` is zero), and no message shows its name: errors use `Fun.ParamText`, the parameter as it is written. The checker puts the matches for all patterns into the innermost lambda (`takeApart` in `typechecker/expr.go`): `\(a, b) c -> e` is `\p c -> match p when (a, b) -> e` in the typed program. That is why nothing after it knows of them, and a call with some of the arguments works as always. A pattern that does not match every value is an error at the parameter (`checker.parameter`), and a name twice in the parameters of one function is one in the parser.
- **Alternatives in patterns** (`ast.POr`, rules in `docs/or-patterns-spec.md`): `parsePattern` reads `a | b`, and `parseAlternative` one of them, for places where `|` means something else. A variable is one symbol in all alternatives, and the resolver requires that all have the same ones. The checker keeps the types that the first one gives them (`checker.alternatives`). In `coverage.go` a `shape` has `alts`, which count like rows of their own (`apart`). At the end of `core.Specialize`, `core/alternatives.go` takes the variables out: if the arm uses none of them, the `POr` stays, as a question about the value, and `ir.Verify` requires that it has no variables. Otherwise each alternative becomes an arm with variables of its own that calls a local function with the body, which `loops.go` makes a part of the function around it where it can. So the backends never bind anything in a `POr`: Go makes `case a, b:` or a condition of it (`goGen.conditions`), JavaScript a condition. `codegen/alternatives_test.go` has random ones and works out itself what they give.
- **There is no token `<-`**: `isArrow` sees `<` and `-` without a space between them, and it is only asked at the start of a line. So `x<-1` compares in every other place.
- **Lines that only do something** (`typechecker/effects.go`): in a `let` and in a `test` their type has to be `()`. A line whose type is not known yet waits in `checker.lines` until the end of the definition that the type belongs to (`decideLines`, by the level of the variable), so that the order of arms and functions makes no difference. If nothing has decided it by then, it becomes `()`. The line is a `core.Let` of `_`. The type is inferred and not taken inwards, so that the error is about the line and not about a part of it.
- **`x <- e`** (`typechecker/arrows.go`) becomes a `core.Match` with an arm for `Ok` and one for `Err` that makes a new `Err`, or the same for `Just` and `Nothing`. So nothing after the checker knows about it. `resolve.Program.Endings` has the symbols of these constructors, whatever is imported. The type of `e` says which of the two it is, or else the type that the `let` has to have. What comes after it is checked with the reason `becauseArrow`, for errors that speak of the line (`explainAfter`, `explainOuter`).
- **`let` requires `in`**: In expression contexts (match arms, function bodies, lambdas), `let x = expr in body` requires explicit `in`. `caseArmCol` bounds a line, so that it can't eat tokens at its own column or before, and `noIn` makes the errors for a missing `in`. Top-level and test-body `let` bindings (`Let{InExpr: nil}`) are unaffected — those contexts loop over independent expressions.
- **Pipe** `|>`: left-associative, means function application, except that `x |> f` evaluates `x` before `f` (`Pipe` in `ast.App` and `core.App`).
- **Trailing lambda**: when `\` appears after a function application (not inside `isAtomStart`), `parseApp()` treats it as the last argument. Sets `caseArmCol` to the function head's column so the lambda body terminates when indentation drops. Enables `Decoder \json -> ...` and `spawn \_ -> ...` without wrapping parens. One-line lambdas still use parens.
- **Traits**: `trait`/`impl` (Rust-style naming) for ad-hoc polymorphism. Single-parameter traits. Which impl a use has follows from types (see "Typed program"), and nothing looks for an impl while the program runs. A method of a known impl is a call of that impl's function. Otherwise the function has a parameter for each constraint, a dictionary with the methods (`ir/dicts.go`). Dictionaries that depend on nothing are made once, when the program starts, and others at most once in each call of the function that needs them. `Prelude.rex` auto-loaded with `Eq`, `Ord`, `Show` and instances for primitives, lists and unit. Parameterized instances: `impl Show (List a)`, `impl Eq (Maybe a)`, etc. — `ImplDecl.TargetType` is `TySyntax`. The checker finds impls by trait and type (`instanceKey`), so one impl covers a type with any arguments: `impl Show (List Int)` is an error. A module knows the impls of everything that it imports, also through others, whether it names the types or not (`knowledge`). **Compile-time constraint tracking**: `Scheme.Constraints` tracks trait requirements on type variables. Constraints are inferred when trait methods are called (e.g., `compare` → `Ord`), propagated through function calls, and checked when type variables resolve to concrete types. A signature has to state them: `Ord a => ...`. `TokFatArrow` (`=>`), `TyConstrained` AST node, `TyConstraint`. So do `==`, `<` and `${...}`.
- **Strings are lists of code points**, also in JavaScript, where a string has UTF-16 units. `String.mjs` has a fast way for strings without surrogate pairs. `<` and `compare` go through `$less` there, unless one side is a literal for which it makes no difference. In the runtime, `print` collects text until its line ends if the host only has a console.
- **String interpolation**: `"hello ${expr}"` — lexer emits `TokInterp` with `[]InterpPart`; parser produces `ast.StringInterp{Parts}`; a part that is no `String` needs `Show` and becomes text right after it was worked out (`core.Interp.Shows`). `print` and `println` are Rex functions that use `Show` too and give `()`, around externals that write a `String`: an external gets no impls. Nothing looks at a value at run time to show or compare it. `\$` escapes literal `$`. Nested interpolation (`"${f "inner ${x}"}"`) supported via mutual recursion in lexer (`skipInterp`/`skipString`).
- **Multi-line strings**: `"""..."""` triple-quoted strings. Lexer-only feature — produces same `TokString`/`TokInterp` tokens. First newline after opening `"""` stripped. Lone `"` or `""` inside allowed; only `"""` closes.
- **A comma after the last element** is allowed in lists, tuples, records and imports, in patterns and types too (`parser.nextPart`), and `rex fmt` writes it where each element has a line.
- **Type annotations**: `name : TypeSig` on a separate line before the binding. Parser detects lowercase ident + `:` in `ParseTokens`. See "Signatures are checked". A type in an annotation ends where the next line starts at or left of the annotation's column, so the same parser works for trait methods and record fields.
- **Test framework**: `test "name" = body` / `assert expr`. `rex test` runs them. Every line of a test is a definition with `let` or gives `()`, also the last one, so a comparison without `assert` is an error. If an `assert` in a test compares two values, `core.Assert.Show` has evidence to show them (`finisher.canShow`), and the IR only makes the texts once it is false. A type that cannot be shown is no error: the message has no values then. An `assert` in other code never shows any, so that it adds nothing to a program. A module means the same with and without its tests: its types are final before they are checked, so a test cannot decide what an actor of the module takes. The error shows the signature to write (`advice.go`).
- **Stdlib embedding**: `.rex` files embedded via `//go:embed` in `internal/stdlib/embed.go`. The Prelude exports what other modules can use of it, like any module.

## Conventions

- Every new language feature needs: lexer token (if needed, then also in the grammar of `editors/vscode`) + AST node + parser rule + IR lowering + codegen for both targets + tests + conformance case + example file
- Example files in `examples/` are test-only (run with `rex test`); programs that produce output have `export main`
- No bare expressions at top level in `.rex` files — only declarations
- `gofmt -w .` before committing
- Comments use `--` in `.rex` files
- **Never commit or push unless explicitly asked** — each request is one-off, not a standing instruction
- **Prefer the pipe operator `|>`** when writing Rex code — use it to make data flow read left-to-right instead of deeply nesting function calls. E.g., `list |> map f |> filter g` over `filter g (map f list)`.

### `.rex` formatting style

`rex fmt` takes care of the layout: 100 characters, 4 spaces, commas at the end and after the last element. `docs/formatter-spec.md` has all rules. The most important ones:

Branch bodies always go on the next indented line — never on the same line as `->`, `then`, or `else`:

```rex
-- match arms
match lst
    when [] ->
        0
    when [h|t] ->
        1 + length t

-- if-then-else
if n == 0 then
    []
else
    match lst
        when ...
```

Trailing lambda: when a multi-line lambda is the last (or sole) argument to a function, write it without parens — the parser bounds the body by indentation (same `caseArmCol` mechanism as `match`/`test`). One-line lambdas keep parens.

```rex
-- good: trailing lambda (multi-line, last argument)
Decoder \json ->
    match json
        when JStr s ->
            Ok s
        when _ ->
            Err (DecodeError { path = [], message = "expected a String", value = json })

-- good: one-line lambda keeps parens
map (\x -> x + 1) list

-- good: non-last argument keeps parens
map (\x -> f x) list
```

`in` always goes on its own line — never at the end of the binding line. Chained `let ... in let ... in` should use let-block syntax instead.

```rex
-- bad: in at end of line
let msg = receive me in
send other msg

-- good: in on its own line
let msg = receive me
in send other msg

-- bad: chained let-in
let _ = println "hello" in
let x = computeStuff () in
x

-- good: let-block
let
    println "hello"
    x = computeStuff ()
in x

-- good: let-block, multi-line continuation
let
    println "hello"
    x = computeStuff ()
in
match x
    when Ok v ->
        v
    when Err _ ->
        0
```

A line that only does something stands there without a name. `_ = e` is for a result that is ignored on purpose. An `Err` or `Nothing` that is only passed on needs no `match`: `x <- e`.

One blank line between top-level definitions; two blank lines between sections. Stdlib modules use `-- # Section` headers and `-- | doc` comments above each function. Every stdlib function should have its tests immediately after its definition — not grouped at the bottom of the file.

Exports: `export` on its own line above each exported function. For types, `export` is inline: `export type Foo = ...` or `export opaque type Foo = ...`. Standalone `export name, ...` lists only for re-exporting builtins (e.g., IO.rex, Env.rex).

```rex
-- good: export above function
export
rngMake : Int -> Rng
rngMake seed = ...

-- good: export inline with type
export type Rng = Rng Int
export opaque type Rng = Rng Int
```

## Planned work (ordered by dependency)

### Data structures & types

- [x] Map/Dict — `Std:Map` AVL tree, sorted by `Ord` trait
- [x] Records — `type Person = { name : String, age : Int }`, field access, pattern matching, update syntax `{ rec | field = val }` with nested dot-paths
- [x] String interpolation — `"hello ${name}"` with `Show` trait dispatch
- [x] Type aliases — `type alias Name = String`
- [x] Multi-line strings — `"""..."""` triple-quoted, first newline stripped, escapes and interpolation work as normal
- [x] Number literals — hex (`0xFF`), octal (`0o77`), binary (`0b1010`), underscores (`1_000_000`), exponents (`1.5e-3`, always a `Float`)
- Char type vs expanded String — decide later

### Module system

- [x] Stdlib modules — `import Std:List`, `import Std:Map as M`, etc.
- [x] User modules — `import Utils`, `import Lib.Helpers as H`; resolved from the `src/` directory of the project; dots map to directories; circular imports detected
- [x] Opaque types — `export opaque type Email = Email String`; type name available for annotations, constructors hidden from importers
- [x] Package system — `rex.toml` with git and path dependencies; `rex init`, `rex install`; package namespace in imports (`import pkg:Module`). The `rex.toml` of a package is written by somebody else: `manifest.Read` checks the names in it, because `rex install` replaces the directory `rex_modules/<name>`. It writes the origin of a copy into `.git/rex-source` there, so that the loader can warn if `rex.toml` asks for another version

### Stdlib

- [x] List — map, filter, foldl, foldr, sort (Rex code around an array of the host, so that the function can wait for a message), zip, concat, flatMap, range, repeat, find, partition, intersperse, indexedMap, maximum, minimum, …
- [x] Map — AVL tree sorted map (insert, lookup, remove, update, upsert, foldl, …)
- [x] Set — `Std:Set`, opaque, around a `Map a ()`; `foldl` takes a function like that of `List`, not of `Map`. Its impls of `Encode` and `Decode` are written by hand (an array), because the type is opaque
- [x] Result — Ok/Err, map, mapErr, andThen, withDefault, try (catch div/mod by zero), RuntimeError ADT
- [x] String — length, toUpper, toLower, trim, split, join, contains, charAt, substring, indexOf, replace, repeat, padLeft, padRight, words, lines, charCode, fromCharCode, parseInt, parseFloat, …
- [x] Math — fromInt, abs, min, max, pow, trig, log, exp, pi, e, clamp, …
- [x] IO — readFile, writeFile, appendFile, listDir (return Result), fileExists, readLine (Maybe: Nothing at the end of the input)
- [x] Env — getEnv (Maybe), getEnvOr; only native
- [x] Json — parse, stringify, Json ADT, encode/decode helpers; `Encode` and `encodeString`
- [x] Process — actor model: `spawn`, `send`, `receive`, `receiveTimeout`, `call`, `tryCall`, `monitor`; FIFO mailboxes without a limit; `Pid a` opaque type; require `import Std:Process`. The rules are in `docs/actors-spec.md`
- [x] Parallel — `pmap`, `pmapN`, `numCPU`; parallel map over lists using actors; bounded parallelism via chunking
- [x] Json.Decode — Elm-style decoder combinators: `decodeString`, `field`, `at`, `index`, `string`, `int`, `float`, `bool`, `null`, `list`, `dict`, `map`, `map2`, `decode`, `with`, `andThen`, `oneOf`, `maybe`, `succeed`, `fail`; structured `DecodeError` record (`path`, `message`, `value`) with path tracking through `field`/`index`/`list`/`dict`/`optionalField`; `errorToString` for human-readable messages; `Decode` with `decoder`
- [x] Convert — `toResult` (Maybe→Result), `toMaybe` (Result→Maybe), `fromMaybe` (Maybe→Result); cross-conversion between Maybe and Result
- [x] Stream — lazy streams via thunks (`type Stream a = Empty | Cons a (() -> Stream a)`); pure Rex, no Go builtins; `fromList`, `repeat`, `iterate`, `from`, `range`, `map`, `filter`, `flatMap`, `take`, `drop`, `takeWhile`, `dropWhile`, `zip`, `zipWith`, `toList`, `foldl`, `head`, `isEmpty`, `indexedMap`; supports infinite sequences
- [x] Net — TCP networking: `tcpListen`, `tcpAccept`, `tcpConnect`, `tcpRead`, `tcpWrite`, `tcpClose`, `tcpCloseListener`; opaque `Listener` and `Conn` types; all operations return `Result`; `tcpListen` returns `(Listener, Int)` tuple for port-0 usage
- [x] Http.Client — `fetch`, `getJson`, `postJson` and what makes requests; waits for the answer on both targets. `docs/http-client-spec.md` has the rules, among them what is made equal between Go and `fetch()` of a browser. `platform exchange` has a Go function natively, and in a browser an actor that waits for a callback. Its externals only take simple types, so its `Request` is no `Rex_Request` in Go (`Types` in `ir/lower.go`), and a program can have `Std:Http.Server` too
- [x] Random — `Std:Random` with pure seed-based API (`rngMake`, `rngInt`, `rngFloat`, `rngBool`, `rngList`) and actor facade (`randomInt`, `randomFloat`, `randomBool`, `shuffle`); xorshift32 algorithm; opaque `Rng` type; one external (`systemSeed`)
- [x] Bitwise — `Std:Bitwise` with `bitAnd`, `bitOr`, `bitXor`, `bitNot`, `shiftLeft`, `shiftRight`; all operate on `Int` with 64 bits, in JavaScript too
- [x] DateTime — `Std:DateTime` with `Instant`/`Duration` opaque types, `DateTimeParts` record, `Weekday` ADT; pure Rex calendar math (Hinnant algorithm), formatting/parsing; 2 externals (`dateTimeNow`, `dateTimeUtcOffset`)
- [x] Js — `Std:Js` generic JS FFI primitives: `JsRef` opaque type, `jsGlobal`, `jsGet`, `jsSet`, `jsCall`, `jsNew`, `jsCallback`, `jsFrom*`/`jsTo*` conversions, `jsNull`; browser-only (overlay-only via `Js.browser.rex`); JS codegen replaces calls with inline JS
- Html and Browser moved to `tea-rex` web framework package (separate repo)

### Language ergonomics

- [x] Traits v1 — `trait`/`impl`, `Eq`/`Ord` in Prelude
- [x] Test framework — `test "name" = …` / `assert expr`, `rex test`
- [x] Type annotations — optional `add : Int -> Int -> Int` before a binding, also in a `let`; the body is checked against them
- [x] `Num` — arithmetic for `Int` and `Float` in one function
- [x] Let-blocks — `let` + indented lines + `in`
- [x] Lines that only do something, and `<-` for `Result` and `Maybe` (`docs/let-spec.md`)
- [x] Patterns as parameters: `\(name, age) -> ...`, `distance (x1, y1) (x2, y2) = ...` (`docs/param-patterns-spec.md`)
- [x] `platform name : Type`: what the files for each target have to define. `rex check` checks both targets (`docs/platform-spec.md`)
- [x] Small additions to the syntax: `(f x).name`, negative numbers in patterns, `\u{e9}`, `1e5`, signatures and records without parentheses in a `let` (`docs/small-syntax-spec.md`)
- [x] Alternatives in patterns: `when A | B ->` (`docs/or-patterns-spec.md`)
- [x] Traits v2 Phase 1 — parameterized instances (`impl Show (List a)`, `impl Eq (Maybe a)`, etc.)
- [x] Traits v2 Phase 2 — constraint tracking in types (`Ord a => ...`), compile-time enforcement
- [x] Derived `Show`, `Eq` and `Ord` for every type, which operators, `${...}` and `println` use
- [x] Derived `Encode` and `Decode` for every type: `encodeString x`, `Card:decode text`, `decoder`. The JSON is the same on both targets; `docs/derive-spec.md`, section 5, has the format, which is frozen, and the values that do not come back
- [x] Exhaustiveness checking — `coverage.go` (Maranget); rejects non-exhaustive `match`, `let` patterns and parameters with examples of missing values, also inside records; warns about unreachable arms
- ~~Typed holes~~ — skipped; hover in the language server shows the types of what is there.

### Error experience

- [x] Type error line numbers — AST nodes carry their line, and the type checker makes its errors with `errorAt(line, ...)`. The driver adds the file and the source line (`internal/diag`)
- [x] The exact place: file, line and column, and the wrong part of the line underlined
- [x] All mistakes that have nothing to do with each other in one run
- [x] Syntax errors that say what is missing or what to write (`parser/messages_test.go` has the texts)
- [x] Failures say the file and the line, and an `assert` in a test shows the values that it compares
- Stack traces on runtime errors (maybe)

### Compilation (Go backend)

Compile Rex to Go source code, then `go build` to produce a native binary. Pipeline: `source → parse → typecheck → IR → Go codegen → go build → binary`. `rex build --keep-go` keeps the generated code in `<name>_go/`.

Ordered by dependency — each step builds on the previous:

1. [x] **Scaffold + hello world** — `internal/codegen/golang.go` with `EmitGo(prog)`; `rex build --keep-go` in `cmd/rex/main.go`; `main _ = 0` emits Go `main()` + `os.Exit()`; write `.go` file, run `go build`
2. [x] **Primitives + arithmetic** — Int (`int64`), Float (`float64`), Bool, String, Unit; arithmetic, comparison, logical operators; `println`/`print` builtins; `if/then/else`; let bindings → Go local variables
3. [x] **Functions + closures** — top-level functions → Go functions; closures → Go closures; currying via partial application helpers; functions as values (`func(any) any`)
4. [x] **ADTs + pattern matching** — ADTs → Go interfaces + structs (tag + fields); pattern matching → type switches / if-else chains; constructor functions
5. [x] **Strings, lists, tuples** — strings → `string`; lists → cons cells (Go structs) or slices; tuples → generated struct types by arity; pattern matching on all three
6. [x] **Records** — record types → Go structs; field access, record update (clone + modify); record patterns
7. [x] **Tail call optimization** — loops in the IR, shared with JavaScript
8. [x] **Traits** — dictionaries from the IR: a Go interface for each trait, a struct for each impl
9. [x] **Stdlib** — pure Rex stdlib compiles through same pipeline; IO/Net/Env → Go stdlib calls
10. [x] **Actors** — `spawn` → `go func()`, with a mailbox of any size; see "Actors" under Architecture notes

Key design decisions:
- **Polymorphism**: `any` for type parameters, real types for everything else
- **Closures**: Go closures capture variables naturally; currying needs wrapper functions
- **Actors**: goroutines are a direct match for Rex's actor model

### Go backend as primary runtime (DONE)

The tree-walking interpreter has been removed. Go compilation is the only execution path:
- `rex file.rex` — compiles to Go, builds, and runs
- `rex build file.rex` — produces a standalone binary. It replaces a file only if that is a compiled program, by its first bytes
- `rex test file.rex` — compiles with test runner, builds, and runs
- `internal/eval/` deleted entirely
- Stdlib companion `.go` files use generated Rex types directly (`Rex_Request`, `RexList`, etc.)

### Compilation (JS backend — browser)

Compile Rex to JavaScript for browser deployment. Pipeline: `source → parse → typecheck → IR → JS codegen → Main.mjs + index.html`. Command: `rex build --target=browser`.

Ordered by dependency — each step builds on the previous:

1. [x] **Scaffold + hello world** — `internal/codegen/javascript.go` with `EmitJS(prog, companions, mode)`; `rex build --target=browser` in `cmd/rex/main.go`; `main _ = 0` emits `Main$main(null)`, with an empty list of arguments. Writes `Main.mjs` + `index.html` to `dist/`.
2. [x] **Primitives + arithmetic** — numbers (JS `number` for both Int and Float), Bool, String, Unit (`undefined`, so that it differs from the empty list); arithmetic, comparison, logical operators; `println`/`print`; `if/then/else`; let bindings → `const` declarations
3. [x] **Functions + closures** — top-level functions → JS functions; closures work naturally; currying via nested arrow functions; all values are JS dynamic types (no boxing needed)
4. [x] **ADTs + pattern matching** — constructors → objects `{$tag: "Red"}` with field access `._0`, `._1`; a constructor without arguments is one object for the whole program (`sharedValue`), and nothing compares objects by identity; pattern matching → if/else chains checking `.$tag`
5. [x] **Strings, lists, tuples** — strings → JS strings; lists → `{$tag: "Cons", head, tail}` / `null` for nil; tuples → arrays `[a, b]`; pattern matching on all three
6. [x] **Records** — plain JS objects `{x: 10, y: 32}`; field access → `.field`; record update → spread `{...rec, field: val}`
7. [x] **Tail call optimization** — loops in the IR, shared with Go
8. [x] **Traits** — dictionaries from the IR: a class for each impl
9. [x] **Stdlib** — pure Rex stdlib through same pipeline; IO builtins → `console.log`
10. [x] **Actors** — generators for what may wait for a message, and a scheduler that runs them as tasks. No async, no `worker_threads`: an event runs everything until all actors wait, so a click has changed the page when its handler returns

Key design decisions:
- **No boxing needed**: JS is dynamically typed — everything is already `any`
- **Closures**: arrow functions capture variables naturally; currying is trivial
- **No compilation step**: emit `.mjs` and run directly in browser
- **Actors**: only what may wait is a generator (`ir.Waiting`), all other code stays as fast as it is without actors. `main` and tests are tasks too. In Node.js without a page, a program ends like a native one
- **Target overlays**: `--target=browser` enables `.browser.rex` module overlays (e.g., `Js.browser.rex` loaded for `import Std:Js`)
- **Js FFI**: `Std:Js` provides generic JS interop — `JsRef` opaque type; `jsGlobal`, `jsGet`, `jsSet`, `jsCall`, `jsNew`, `jsCallback`; `jsFrom*`/`jsTo*` conversions; `jsNull`. These are externals that the JS codegen implements itself (`jsStdlib`).

### Browser Framework (TEA + Virtual DOM) — moved to tea-rex

Html (VDOM types, elements, attributes, events, renderToString, diffing/patching) and the TEA runtime (`browserMount`) now live in the `tea-rex` web framework package. The language provides `Std:Js`, `Std:Net`, and `Std:Process` as building blocks.

### Tooling

- [x] `rex fmt` — one layout for all files (`docs/formatter-spec.md`), also in the language server; see "Formatter" under Architecture notes
- [x] VS Code extension (`editors/vscode`): colours and `rex lsp`. It is not in the marketplace
- [x] `rex lsp` v2 — diagnostics (all errors, and todo warnings), hover, go to definition, highlight, outline, completion, formatting, all uses of a name in a project, and rename; see "Language server" under Architecture notes. Not there: renaming a module, which is a file

### Before going public

- Try `go install github.com/maggisk/rexlang/cmd/rex@latest` once the code is published. `go install ./cmd/rex` works
- The README says to build from a clone. When the code is public, `go install ...@latest` is shorter

## Key decisions already made

- **`()` unit**: zero-element tuple; `TUnit = TCon("Unit", [])` already existed; added `ast.Unit`, `ast.PUnit`, `VUnit`, `parse_atom`/`parse_atom_pattern` handling
- **Error handling**: IO functions return `Result ok String` instead of raising; `getEnv` returns `Maybe String`; use `Std:Result` or `Std:Maybe` to handle failures
- **Type system**: full Hindley-Milner inference; optional Elm-style annotations (`name : TypeSig` on separate line before `let`)
- **Compilation targets**: Go (native) and JavaScript (browser). WasmGC was dropped and its code is gone.
- **Concurrency**: actors are a stdlib library / set of builtins, not a language feature. `Std:Process` ships `spawn`, `send`, `receive`, `receiveTimeout`, `call`, `tryCall` and `monitor`. Require `import Std:Process` — not injected globally. Go backend: goroutines. JS backend: generators and a scheduler. Same rules on both (`docs/actors-spec.md`).
- **No hot reloading** for now
- **Exhaustiveness checking**: `pattern()` turns each pattern into a `shape`; `coverage.go` finds values that no arm handles and arms that get none. An unreachable arm is a warning, not an error
- **No guards in pattern matching** (not planned)
- **Import system**: Three forms: `import Std:List (map, filter)` — selective stdlib import; `import Std:List as L` — qualified stdlib import; `import Utils (foo)` or `import Lib.Helpers as H` — user module import. Types and traits are imported by name like values: `import Std:Maybe (Maybe, Just, Nothing)`. An import by name brings in everything that has it, so a record type comes with its constructor, but another type without its constructors. `L.map`, `A.Msg`, `when A.Click n ->`, `A.Model { ... }`, `A.Model:show` and `impl S.Shape A.Msg` work with a qualified import. `Std:` namespace resolves to embedded stdlib files. Bare uppercase ident = module of the same package from its `src/`; colon-prefixed = namespaced (Std, packages). Dots in user module paths map to directories: `Lib.Helpers` → `src/Lib/Helpers.rex`. Package imports use the package name as namespace: `import pkg:Module`. Impls are not imported, they apply everywhere. Circular imports are errors that show the circle. An import of something that is not exported, or a type that is not imported, is an error that says what to write (`resolve/suggest.go`).
- **Export system**: Explicit exports via `export name` on its own line before the binding, or `export type`/`export trait` inline on declarations. Standalone `export name, ...` also works for re-exporting builtins (e.g., `export readFile, writeFile` in IO.rex). Convention: place `export name` on a separate line before the definition to keep function names aligned. `Exported bool` field on `Let`, `LetRecBinding`, `LetPat`, `TypeDecl`, `TraitDecl`, `ExternalDecl` AST nodes. `Export` nodes and the `Exported` flags give what others can import (`resolver.export`). A module can also export what it imports. It is an error to export a name that does not exist. Types and traits are exported as names of their own; for an opaque type that is the only one.
- **`length` name collision**: importing both `length` by name is an error. Use `import Std:List as L` and `import Std:String as S`, then `L.length` vs `S.length`.
- **Traits v1**: `trait`/`impl` with Rust-style naming. Single-parameter traits only. Prelude auto-loaded with `Ordering`, `Eq`, `Ord`, `Show` and instances for `Int`, `Float`, `String`, `Bool`. Comparison operators (`<`, `>`, `<=`, `>=`) extended to String (lexicographic) and Bool (`false < true`). `where` is a keyword.
- **String interpolation**: `"hello ${expr}"` syntax. Lexer scans `${...}` with mutual recursion (`skipInterp`/`skipString`) to handle nested strings; emits `TokInterp` containing `[]InterpPart`. Parser produces `ast.StringInterp{Parts []Expr}`. The type of each part needs `Show`. See "String interpolation" under Architecture notes for how parts become text. `\$` produces literal `$`. Strings without `${` produce normal `TokString` (backward compatible).
- **Multi-line strings**: `"""..."""` triple-quoted strings. Handled entirely in the lexer — no new token types, parser/typechecker/eval unchanged. Opening `"""` detected by checking the two chars after the initial `"`. First newline after opening `"""` is stripped. Closing `"""` is three consecutive unescaped `"`. Lone `"` and `""` inside the string body are allowed. Escapes and `${expr}` interpolation work identically to regular strings. `skipString` also handles triple-quoted strings inside interpolation expressions. Produces the same `TokString`/`TokInterp` tokens. Line numbers tracked through the string body for correct error reporting.
- **Test framework**: Zig-inspired `test`/`assert` keywords.
- **Characters by number**: `\u{e9}` in strings and tagged templates (`scanCharacter` in the lexer). What an escape stands for is never the start of an interpolation or the end of a string.
- **Equality and order**: `==` and `<` work on every type that has `Eq` and `Ord`, which are derived for all types whose values contain no function and nothing of the host language. This means `Just 42 == Just 42` works, and `Todo < Done` is true if `Todo` is declared first.
- **Mutual recursion in types**: `declareTypes` registers all type names before it resolves constructors and aliases, so types can refer to each other in any order.
- **Std:Json**: `parse : String -> Result Json String` is a parser in `json.go` and one in `Json.mjs` with the same structure and the same messages, which say line and column. `JSON.parse` does the work in JavaScript where it cannot differ: not for errors, keys that are numbers, half surrogate pairs and numbers that are too large. `conformance/json_test.go` compares both with Go's own package. `parse` takes 500 lists and objects inside each other, which a decoder that uses itself can take too in JavaScript. `stringify` is Rex code around `quote`, and uses no stack for levels. Single ADT: `type Json = JNull | JBool Bool | JStr String | JNum Float | JArr [Json] | JObj [(String, Json)]` — arrays and objects use standard Rex lists and tuples (no separate `JsonList`/`JsonObj` types). An `Int` beyond ±(2^53 - 1) has no exact number of its own in it: `Decode.int` refuses those, and `encode` rounds them.
- **Stdlib test runner**: `rex test` runs tests. `test "name" = body` declares inline test blocks; `assert expr` checks a Bool at runtime. Normal execution skips tests. Tests are type-checked in all modes but only evaluated in test mode. `--only=<pattern>` filters tests by name. `--target=browser` runs them as JavaScript under Node.js. Duplicate test names are rejected at compile time.
- **Let-block**: `let` on its own line, followed by indented lines, terminated by `in`. Detected when the token after `let` is on a different line and at a greater column. Parser uses `caseArmCol` to bound each line. See "Let-block" under Architecture notes. `and` keyword is only for `let rec ... and ...` mutual recursion — removed for non-recursive `let`.
- **`main` entry point**: `export main args = ...` with type `List String -> Int`. The return `Int` is used as the process exit code. If it can have this type, it counts as a use with it in every command, so the types of a module never depend on what is done with it (`checkMain`). Where nothing starts with it, that is never the reason for an error: the module is checked again without it (`program.check`). That it has to is only checked where the file is run or compiled as a program, and by `rex types` if `main` is exported; every command that makes a program also checks that there is one (`checkHasMain`). For `rex test`, `rex check`, the editor and imports, a `main` with another type is a function like any other, so a library can have one. The checker accepts any type that covers it, so `main _ = 0` (type `a -> Int`) is fine. `main` has to be written as a function with a parameter.
- **Bare top-level bindings**: `name params = body` at top level — no `let` required. Parser detects a lowercase name with parameters and `=` in `ParseTokens` via `isToplevelBinding()` and calls `parseToplevelBinding()`, producing `Let{Recursive: true, InExpr: nil}`. All top-level `let` bindings (parsed via `parseExpr → parseLet`) also auto-set `Recursive: true` when `InExpr == nil`. Mutual recursion between separate top-level bindings is detected automatically (see "Top-level bindings" above). `let`/`let rec` remain for expression-level bindings (with `in`). `export name params = body` works via `parseExport()` checking `isToplevelBinding()` before falling through to the ident-list case.
- **Std:Process**: builtins `spawn`, `send`, `receive`, `receiveTimeout`, `call`, `tryCall`, `monitor`. Require `import Std:Process` — not injected globally. `spawn` passes the new actor its own pid, and only with that can it `receive`. `call` is `Pid b -> (Pid a -> b) -> a` — the function that makes the message gets a pid for the answer. If the actor has ended, `call` fails and `tryCall` returns `Err ActorDied`. **Important**: recursive loops inside `spawn` must use `in` syntax (`let rec loop n = ... in loop 0`) so the loop body doesn't greedily consume the initial call.
- **Maybe in Std:Maybe**: `type Maybe a = Nothing | Just a` moved from Prelude to `Std:Maybe` module. Require `import Std:Maybe (Maybe, Just, Nothing)`. Prelude retains only `Ordering`, `Eq`, `Ord`, `Show`.
- **Explicit imports**: Only core builtins (`not`, `error`, `todo`, `showInt`, `showFloat`) are available globally. All other builtins (IO, Math, String, Env, Process) require module imports. `Std:Convert` provides cross-conversion between Maybe and Result (`toResult`, `toMaybe`, `fromMaybe`).
- **Std:Net**: TCP networking module with 7 Go builtins: `tcpListen` (returns `(Listener, Int)` for port-0), `tcpAccept`, `tcpConnect`, `tcpRead` (4096-byte buffer, EOF → `Err "EOF"`), `tcpWrite`, `tcpClose`, `tcpCloseListener`. Opaque `Listener` and `Conn` types (no type params). All IO operations return `Result`. Require `import Std:Net`.
- **`match`/`when` syntax**: Pattern matching uses `match expr` + `when pat -> body` arms (not `case`/`of`). `match` and `when` are keywords; `case` and `of` are not reserved and can be used as identifiers. Parser: `parseMatch()` consumes `match`, parses scrutinee, then loops over `when` arms at the same column (`firstWhenCol`). `caseArmCol = firstWhenCol` bounds arm bodies. Nested matches work because inner `when` arms are indented further right than outer `firstWhenCol`. `MatchArm` has `Line`/`Col` fields for error reporting.
- **Traits v2 Phase 1 — parameterized instances**: `impl Show (List a)`, `impl Eq (Maybe a)`, etc. `ImplDecl.TargetType` is `TySyntax`. Parser's `parseImplTarget()` handles parenthesized type expressions (`(List a)`, `(a, b)`). An impl is found by trait and `types.Target`, which is the type without its arguments (for a tuple with its size). Prelude.rex has `Show/Eq/Ord` for lists and `()`, and Map.rex for `Map k v`, which compares what is in a map and not its tree. Other types have derived ones.
- **Traits v2 Phase 2 — compile-time constraints**: `types.Constraint{Trait, Param}` in `Scheme.Constraints` says what a type parameter needs. Trait method calls (e.g. `compare`, `show`), comparisons (`Eq`, `Ord`), `${...}` (`Show`) and arithmetic (`Num`) create constraints. Parser: `tryParseConstraintPrefix()` handles `Ord a => ...` and `(Eq a, Show a) => ...` via backtracking. AST: `TyConstrained{Constraints, Inner}`. `SchemeToString` renders `Ord a => [a] -> [a]`. **What an impl needs** follows from its method bodies (`instance.needs`, worked out in `requirements.go`): `impl Eq (List a)` calls `eq` on elements, so it needs `Eq` of argument 0, and `Eq (List T)` checks `Eq T`. The needs of another trait are recorded as such (a `Show` impl that calls `compare` needs `Ord`), and a type argument that no method touches needs nothing. Impls can use each other and unsigned helpers in circles. Importing a module brings its impls with their needs. A trait method can state needs of its own (`pretty : Show b => a -> b -> String`); an impl may not need more than that.
- **`Type:member` static access (derive-spec §4.3, phase 2)**: `Card:show`, `Int:show`, `Tree:depth` — an uppercase ident immediately followed (no whitespace, same line) by `:` and a lowercase ident in expression position parses to `ast.TypeMember{TypeName, Member, Line}` (adjacency checked via token Line/Col in `parseAtom`; import paths `Std:List`/`pkg:Module` (uppercase after `:`), spaced annotations `x : Int`, constraint prefixes `Ord a => ...`, and `Module.member` DotAccess are all unaffected — a module and a type may share a name). Typechecker (`inferTypeMember`): `T` must be a type in scope, also `A.Msg` (type aliases rejected — use the concrete name); `m` must be a method of exactly one trait that the module knows and that has an impl for `T`, where one in the source counts more than a derived one. Errors: unknown type, no impl providing `m` (names the defining trait(s)), ambiguity (names all candidate traits). What the impl needs of the type arguments becomes constraints on them (e.g. `List:show` requires `Show` of the element type). A method whose type mentions the trait variable only in the result, such as `parse : String -> a`, needs no such form if something decides the type (`parse s + 1`, or a signature); the error for one that is undecided suggests it. In the typed program it is the method like any other, with `ByType` set. In the IR it is a call of the impl's function, like every method of a known impl. Works as a first-class value (passed to `map`/`foldl`, stored in record fields). Tests: `internal/parser/typemember_test.go`, `internal/typechecker/typemember_test.go`, `internal/codegen/typemember_test.go` (both backends).
- **`todo` builtin**: `todo : String -> a` — development placeholder that throws "TODO: message" at runtime. Typechecker emits a warning on every `todo` usage. `--safe` makes a left `todo` an error when running a program too (intended for CI/deploy); other warnings never stop anything. Warnings print in yellow, errors in red (TTY-aware). `Var` AST node has `Line int` for warning source locations.
- **Std:Bitwise**: Six externals: `bitAnd`, `bitOr`, `bitXor` (`Int -> Int -> Int`), `bitNot` (`Int -> Int`), `shiftLeft`, `shiftRight` (`Int -> Int -> Int`). Named functions instead of operators — avoids `|` conflict with ADT syntax and keeps rarely-used operations out of operator space.
- **Std:Random**: Pure seed-based RNG with actor facade. One external (`systemSeed`). The same seed gives the same numbers on both targets. Algorithm: xorshift32 (three XOR-shifts, masked to 32 bits), period ~2^32. Opaque `Rng` type hides internal state. Pure API: `rngMake` (seed → Rng), `rngInt` (range), `rngFloat` ([0,1)), `rngBool`, `rngList` (generate n values) — each returns `(value, newRng)` for deterministic threading. Actor facade: module-level actor holds Rng state; `randomInt`/`randomFloat`/`randomBool`/`shuffle` use `call` for convenient stateful API. `shuffle` sorts by random numbers. Imports `Std:Math (toFloat)` for float conversion and `Std:Process` for actor primitives. For concurrent programs, use the pure seed-based API (give each goroutine its own `Rng`).
- **Opaque types**: `export opaque type Email = Email String` — exports the type name (for annotations) but hides constructors from importers. Consumers can't construct, pattern match, or access fields of opaque types directly — they must use exported smart constructors and accessor functions. `opaque` is a keyword; only valid as `export opaque type`. Works with both ADTs and records. Its name can be imported, its constructors are not exported, and the checker lets only the module itself use the fields (`isClosed`). Trait instances on opaque types propagate normally (e.g., `impl Show Email` works for callers). Tests in `internal/typechecker/opaque_test.go` and `examples/user_modules/src/Email.rex`.
- **Std:DateTime**: Inspired by JS Temporal API. Two externals: `dateTimeNow` (returns Unix millis as Int) and `dateTimeUtcOffset` (returns the local UTC offset in seconds at an instant). Everything else is pure Rex — calendar math uses Howard Hinnant's civil time algorithm (public domain), and `conformance/datetime_test.go` compares it with Go's `time`. `fromLocalParts` says what it does with local times that do not exist or exist twice. Opaque types: `Instant` (millis since epoch) and `Duration` (millis). `DateTimeParts` record: `{ year, month, day, hour, minute, second, millisecond : Int }`. `Weekday` ADT: `Monday | Tuesday | ... | Sunday`. Public API: `now`, `fromMillis`, `fromParts`, `fromLocalParts`, `parse` (format string), `toMillis`, `toParts`, `toLocalParts`, `format`, `formatLocal`, `weekday`, duration constructors (`milliseconds`/`seconds`/`minutes`/`hours`/`days`), `toMilliseconds`/`toSeconds`, `add`/`sub`/`diff`. Format tokens: `YYYY`, `MM`, `DD`, `HH`, `mm`, `ss`, `SSS`. `Instant` and `Duration` have impls of their own of `Show`, and of `Encode` and `Decode`, which use milliseconds. Pipe-friendly: last argument is always "self".
