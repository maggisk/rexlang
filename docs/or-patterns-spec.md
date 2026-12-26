# Alternatives in patterns

Status: **accepted** by the owner on 2026-12-26, and built. `conformance/cases/patterns/` has the examples.

## 1. Why

Arms that do the same have to be written several times, or become a `_`. The first repeats code. The second is worse: when the type gets a new constructor, `_` takes it silently, and the
compiler cannot say that a case is missing.

```rex
-- today, in tea-rex                       -- with this
match live                                 match live
    when LiveText _ at ->                      when LiveText _ at
        at                                         | LiveElement _ _ _ at
    when LiveElement _ _ _ at ->                   | LiveMounted _ at ->
        at                                         at
    when LiveMounted _ at ->
        at
```

In the Rex code that there is, 13 arms have the same body as the next one, and in 5 of them it uses variables of the pattern. So alternatives without variables would not be enough.

Not goals: guards (ruled out), and a name for a whole pattern (section 7).

## 2. What it looks like

```rex
daysIn month =
    match month
        when 4 | 6 | 9 | 11 ->
            30
        when 2 ->
            28
        when _ ->
            31

when Just (Red | Green) ->                 -- inside of a pattern
when (Circle r | Square r, name) ->        -- in a tuple
when Task { state = Open | Waiting } ->    -- in a field
```

- `|` binds weaker than everything else in a pattern but the comma: `Just 1 | Nothing` is `(Just 1) | Nothing`.
- An argument of a constructor needs parentheses, as always: `Just (1 | 2)`.
- Alternatives can go on in the next lines, each of which starts with `|`, further to the right than `when`.
- **In a list, `|` keeps its meaning**: `[a | b]` is a first element and the rest. An element with alternatives has parentheses: `[(Red | Green), x]`, `[(Red | Green) | rest]`.
- Everything that takes a pattern takes this one. Where a pattern needs parentheses, it does too: `\(Circle r | Square r) -> r`, `let (Circle r | Square r) = shape`. There it has to match every
  value, as before.

## 3. What it means

- A value matches if one of the alternatives does. They are tried from left to right, and the first that matches gives the variables: in `(Just x, _) | (_, Just x)`, the left one wins.
- **Every alternative has the same variables**, in any order, and each variable has one type. `_` is no variable.
- The body exists once. Numbers, strings and constructors are still a `switch` in Go. It costs what separate arms would cost, with one exception: natively, an arm that uses variables of its
  alternatives, in a match that is not at the end of a function, costs a function call more (about 1 ns).
- If the arm uses variables of alternatives in several places of one pattern, there is a test for each combination of them. So `(A x | B x, C y | D y)` is tested like four arms.

## 4. Missing and unreachable

- Alternatives count like arms of their own. If `Blue` is missing after `when Red | Green ->`, the error says so as it does today.
- An alternative that can never match gets the warning that an arm gets, at the alternative: in `Red | Green | Red` at the second `Red`. If all of an arm is unreachable, there is one warning for
  the arm.

## 5. Errors

| Code | What the error says |
| --- | --- |
| `Circle r \| Dot` | `r` is not in the alternative `Dot`. All alternatives need the same variables, because the arm can use them |
| `Num n \| Text n` | `n` is `Int` in the alternative `Num n`, but `String` in this one. A variable has one type |
| `Red \|\| Green`, `Red, Green ->` | Alternatives have one `\|` between them: `Red \| Green` |
| `when Red ->` with nothing in it, before another `when` | This arm has no body. If it does the same as the next one: `when Red \| Green ->` |
| `[Red \| Green]` for a list of colours | In a list, `\|` stands before the rest. For alternatives: `[(Red \| Green)]` |

A name that is twice in one alternative stays an error.

## 6. Tools

`rex fmt` keeps them on one line if they are and fit, and otherwise gives each alternative a line. In the editor, a variable is one thing in all alternatives and the body: highlight shows all of its places, and go to definition leads to the first.

## 7. Not now: a name for a whole pattern

`when (Circle _ | Square _) as shape ->` is easy to add later, because `as` is a keyword already. A match on a variable does not need it, since that variable is still there. It only helps for a value inside
of another one, and no code in these repositories asks for it so far.
