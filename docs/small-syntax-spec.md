# Small additions to the syntax

Status: **accepted** by the owner on 2026-12-23 (step 5d of `revival-plan.md`), the last part of step 5.

What is valid today keeps its meaning. Everything here is the same on both targets, and in `rex fmt` and the language server.

## 1. Fields of any expression in parentheses

`(owner task).name`, and `(f x).a.b`. The `.` comes directly after the `)`. It binds like `task.name`, so `show (owner task).name` shows the name. What it needs to know about the type is the
same as for a variable. After anything else, such as `Task { ... }` or `[...]`, parentheses are still needed.

## 2. Negative numbers in patterns

`when -1 ->`, `when -1.5 ->`, also in tuples, lists and fields. The `-` comes directly before the number. As an argument of a constructor it needs parentheses, as in an expression:
`Just (-1)`. The error for `Just -1` says so.

## 3. Characters by number

`"\u{e9}"` is `"é"`: one to six hexadecimal digits, in every kind of string, tagged templates and patterns too. A number that is no character (above `10ffff`, or `d800` to `dfff`) is an error, and
the one for `\u00e9` shows the form with braces.

## 4. Numbers with an exponent

`1e21`, `1.5e-3`, `1e+21`: an `e` or `E`, directly after a number and before digits or a sign with digits. They are always `Float`. So what `show` prints for a `Float` can be written in a program.
One that is too large for a `Float` is an error.

## 5. Signatures in a let

```rex
let
    double : Int -> Int
    double n = n * 2
    names : [String]
    names = []
in ...
```

- The signature stands in the line above its definition and starts in the same column. Without that definition right below it, it is an error.
- For `let rec`, and after `and`, both stand below: `let rec`, then `go : Int -> Int` and `go n = ...` in lines of their own.
- It means what a signature at the top level means: the definition has this type, cannot be less general, and a constraint that is missing is an error that suggests the fix.
- **A type variable that the signature around it has too is the same type.** All others are the signature's own.

  ```rex
  pairs : a -> [b] -> [(a, b)]
  pairs x ys =
      let
          with : b -> (a, b)
          with y = (x, y)
      in map with ys
  ```

  What such a shared variable can do is said where it is introduced. A constraint for it that is not there is an error at the inner signature that names the outer one.
- Only a name can have one, not a pattern and not a line with `<-`. The errors say so.

## 6. Records in a let without parentheses

`let Task { name = n } = task`, and the same with `<-`. Other patterns with a constructor keep their parentheses.

## Not added

- `when h :: t ->`: `[h | t]` does this. The error shows it, with the names from the program if they are simple.
- `when Just Task { done = true } ->`: `Just (Task { done = true })` stays. The error shows it.
