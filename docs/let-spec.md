# Let blocks: effect lines and `<-`

Status: **accepted** by the owner on 2026-12-22 (step 5a of `revival-plan.md`).

## 1. Why

The five projects that use Rex have 103 lines that bind a result to `_`, only to do something, and 29 arms `when Err`, many of
which only pass the error on. Some of the `_ =` lines hide errors: the website deletes all cards, inserts the new ones and ignores both
results. A failed insert loses cards, and nobody is told.

So it should be short to do something and short to pass an error on, and ignoring an error should be visible.

Not goals: a `return` out of a function, `<-` for types other than `Result` and `Maybe`, converting error types.

## 2. What it looks like

```rex
saveCards : Connection -> [Card] -> Result () String
saveCards conn cards =
    let
        println "Saving..."
        _ <- exec "DELETE FROM cards" [] conn
        count <- insertAll conn cards
        text = "${count} cards"
        println text
    in Ok ()
```

A line of a `let` block is one of these, in any order. Each sees the names of those before it:

| Line | Meaning |
|---|---|
| `name params = e`, `(pattern) = e`, `Task { ... } = e` | a definition, as before |
| `name <- e`, `_ <- e`, `(pattern) <- e`, `Task { ... } <- e` | the value in an `Ok` or a `Just`. On an `Err` or `Nothing` the `let` ends there |
| `e` | do it. Its type has to be `()` |
| `name : Type` | the signature of the definition in the next line (`small-syntax-spec.md`) |

All lines start in the same column, and what is further to the right belongs to the line above. Two things follow from that:

- All parameters of a definition have to be in the line of its name, or to begin there if they are patterns (`param-patterns-spec.md`). `add a` with `b = a + b` further right in the next line is an error,
  because it looks the same as a call `add a` with a definition below it.
- A negative number without a space, such as `-1`, can begin a line, also in a `test`. It is not subtracted from the line above, unless it is in `(...)`,
  `[...]` or `{...}` that began there. `- 1` with a space goes on with the line above, like `|>` and `++` in the same column.

The same can stand directly after `let` if there is only one: `let println e in 1`, `let conn <- open path in Ok conn`.

## 3. Effect lines

- The type of the line has to be `()`. A type that nothing in the definition around it decides, before or after the line, becomes `()`. So it makes no
  difference in which order the arms or functions are that decide it.
- Any other type is an error at that line. It says what the line gives and what to do:
  - `Result` or `Maybe`: handle it with `match`, pass the `Err` (or `Nothing`) on with `_ <- ...`, or ignore it with `_ = ...`.
  - a function: an argument could be missing.
  - anything else: give it a name, or ignore it with `_ = ...`.
- `_ = e` stays, for every type. It says that something is ignored on purpose.
- **In a `test`** the lines follow the same rule. Today `x == 3` with a forgotten `assert` is a line that does nothing, and the test
  passes. For a `Bool` the error suggests `assert`.
- The line can be any expression, also an `if`, a `match`, or one that goes on in the next lines, which are indented further.
- `Card n = card` is an error that says to put the pattern in parentheses. A record needs none: `Task { name = n } = task` is a definition, and
  `Task { ... }` without a `=` or `<-` behind it is a line that does something (see `small-syntax-spec.md`).

`print` and `println` return `()` and no longer their argument. So `println x` can be a line. A pipe that shows a value on its way needs a
function of its own: `shown x = let println x in x`.

## 4. `<-`

- `let x <- e in rest` means

  ```rex
  match e
      when Ok x -> rest
      when Err problem -> Err problem
  ```

  and the same with `Just` and `Nothing`. Nothing has to be imported for it. The new `Err` has the type of `rest`.
- Only the `let` that the line is in ends, not the function around it. What the `let` gives is what goes on.
- `rest` has to be a `Result` with the same type of error, or a `Maybe` if `e` is one. The errors say so in terms of the
  line with `<-`: that `rest` is no `Result` (and could be `Ok ...`), that the two error types differ (and `mapErr` converts one), or that one
  is a `Result` and the other a `Maybe`.
- Whether it is a `Result` or a `Maybe` comes from the type of `e`. If that is not known there, it comes from the type that the `let`
  has to have. If that is not known either, it is an error that suggests a signature.
- The pattern has to match every value, as in a `let`. It has no parameters, and `name` cannot be used in `e`.
- `rest` is in tail position if the `let` is, so a loop with `<-` takes no stack.
- `x<-1` and `x < -1` in an expression still compare. `<-` only is the arrow after the name or pattern that begins a line.
- At the top level, and in a `test` in a `let` without `in`, there is nothing that could end, so `<-` is an error there.
