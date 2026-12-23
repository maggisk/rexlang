# Platform declarations

Status: **accepted** by the owner on 2026-12-23 (step 5c of `revival-plan.md`).

## 1. Why

`Http.native.rex` and `Http.browser.rex` add definitions to the module `Http`, and nothing compares the two. In tea-rex, `Http.request` only exists for the
browser, the type `HttpResponse` stands in both files, and the server's versions of `browserMount` have no types. Code that uses such a module works on one target
and fails on the other, or has a mistake that shows only there.

So the file for all targets can say what the files for the targets have to provide.

Not goals: more targets, a default definition that one target replaces, declaring what only one target has.

## 2. What it looks like

```rex
-- Http.rex
export type HttpRequest = { method : String, url : String, ... }
export type HttpResponse = { status : Int, body : String }

platform fetch : HttpRequest -> (Result HttpResponse String -> a) -> ()

export
get : String -> (Result HttpResponse String -> msg) -> Cmd msg
get url toMsg =
    ... fetch ...
```

```rex
-- Http.native.rex
fetch _ callback =
    let _ = callback (Err "there is no fetch on the server")
    in ()
```

`Http.browser.rex` defines `fetch` too, with the host's functions. `export platform name : type` makes the name visible to other modules, also with `export` in the line above.

`platform` only means this at the top level, before a name and a `:`. Elsewhere it stays an ordinary name.

## 3. Rules

- `platform` stands in the file for all targets, `Foo.rex`. In a file for one target it is an error that says where it belongs.
- **Both files define the name**, `Foo.native.rex` and `Foo.browser.rex`: with a definition or as an `external`. A program needs the one for its own target, whether or not it uses the name.
  If it is missing, or the whole file, the error is at the declaration and names the file and what to write there. A definition of the name in `Foo.rex` itself is an error.
- **The type is that of the declaration**, on both targets, for the uses and for the check of the definition. It works like a signature: the definition can be
  more general, and nobody sees that. A definition can have a signature of its own, but it has to say the same, apart from the names of type variables. An `external` too.
- The type can only use what `Foo.rex` itself defines or imports. A type that only a file for one target knows would not be the same on both.
  The same goes for a type that comes from a file for one target of another module, also through an alias or under another name. A host type that both targets have is
  `external type Handle` in `Foo.rex`.
- Whether the name is exported is said by the declaration alone. `export` at the definition is fine if the declaration has it, and an error if not.
- What the files for the targets define beyond the declarations is as before: it is there on that target, and nothing compares it.

## 4. `rex check` looks at both targets

- `rex check` checks a project for native and for the browser. `--target=native` and `--target=browser` check one of them. It says for each target what it found, and fails if
  one of them has an error.
- A module that only exists for one target (`Js.browser.rex` without `Js.rex`) is checked for that one.
- An `external` that a `platform` declaration promises needs its companion function on each target. If one is missing, that is an error.
- A project that is only meant for one target says so in its `rex.toml`, and `rex check` then checks that one:

  ```toml
  [package]
  name = "shop"
  targets = ["native"]
  ```

  Without `targets` it is both. It only decides what `rex check` does without `--target`. If a check fails for one target only, because of a module, an import or an external that
  does not exist there, the error also mentions this setting.
- Externals without a declaration that only the other target has are listed as before, and are no error. Files are only generated for a target
  if the project has companion files for it, so a library with Go code gets no JavaScript files.
