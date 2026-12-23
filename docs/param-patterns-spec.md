# Patterns as parameters

Status: **accepted** by the owner on 2026-12-23 (step 5b of `revival-plan.md`).

## 1. Why

To take a pair or a record apart, a function has to name it first and then use `match` or `let`: `\pair -> match pair when (p, v) -> ...`.
With this, a parameter can be a pattern: `\(p, v) -> ...`.

Not goals: several equations for one function (`f [] = ...` and `f [x|rest] = ...`), and patterns that do not match every value.

## 2. What it looks like

```rex
map (\(name, age) -> "${name}: ${age}") people

distance (x1, y1) (x2, y2) =
    sqrt (square (x2 - x1) + square (y2 - y1))

title (Card { title = t }) =
    t

start () =
    println "started"
```

A parameter is a name, `_`, `()`, or a pattern in parentheses. Inside the parentheses any pattern can stand, also nested ones. This goes for all
functions: lambdas, definitions at the top level, in a `let` (also with `rec` and `and`) and in a test, and the methods of an `impl`.

## 3. What it means

- `\(a, b) c -> e` means `\p c -> match p when (a, b) -> e`, where `p` is a name that nobody can use. So the function takes its arguments as
  before: it can be given fewer than all of them, and a call of itself at its end is still a loop.
- The pattern has to match every value, as in a `let`. Otherwise it is an error that names the parameter as it is written, gives an example of a value
  that is missing, and says to use `match` in the function.
- The variables have one type each, like other parameters. Signatures do not change: `distance : (Float, Float) -> (Float, Float) -> Float`.
- The same name twice among the parameters of a function is an error, whether it is in a pattern or not, except for `_`. (`f x x = ...` was allowed, and
  the first `x` could not be used.)

## 4. What else could be meant

- A line of a `let` or a test, and a definition at the top level, is a definition if a `=` follows the parameters: `f (a, b) = e`. Without it, `f (a, b)` is a
  call. `(a, b) = e` stays a pattern that takes a value apart.
- All parameters stand in the line of the name, or, for a pattern with several lines, begin there.
- A pattern without its parentheses gets an error that says so: `\Card { title = t } -> t`, `\[x] -> x`, `f Nothing = 1`. A literal or a list can never match every
  value, so there the error says that instead.
