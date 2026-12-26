# Layout: what `rex fmt` does with long lines and indentation

Status: **accepted** by the owner on 2026-12-26, and built (`internal/formatter`). Every example here is a test.

## 1. The idea

- **It breaks what is too long, and joins nothing.** A line can have 100 characters. What you have put on several lines stays on several lines, in the layout below.
- **It decides how, you decide where.** Blank lines, comments, names, parentheses and the order of things are yours.
- **The same program comes out.** The result is parsed again. If a declaration would mean something else, it keeps its layout.
- **Formatting twice changes nothing.**

Of 8,937 lines of Rex code in the repositories, 251 have more than 100 characters. 62 of those are mostly one long string, which stays: `rex fmt` never cuts a string, a template or a comment. One that would not even fit on a line of its own does not count, so nothing is broken because of it. A limit of 80 would concern 477 lines, and one of 120 only 107.

Not goals: options (one layout for everybody), changing names or code, aligning things in columns.

## 2. Indentation

One step is 4 spaces, everywhere. Inside of a line, one space stands between things, so columns that somebody has aligned go away:

```rex
-- before
export type HttpResponse =
    { status : Int
    , body   : String
    }

-- after
export type HttpResponse = {
    status : Int,
    body : String,
}
```

## 3. Brackets

A list, a record, a tuple or the fields of a type is on one line or has a line for each element. The opening bracket ends a line, the closing one starts one, and commas are at the end:

```rex
-- before
routes conn =
    [ Get "/" (page conn)
    , handle search (\(query, skip) -> find conn query skip)
    , Static "/static" "static"
    ]

-- after
routes conn = [
    Get "/" (page conn),
    handle search (\(query, skip) -> find conn query skip),
    Static "/static" "static",
]
```

The last element has a comma too, so that a new one below it changes no other line. The language allows that in lists, tuples, records and imports, in patterns and types too. On one line, that comma goes away.

Commas could also stand in front, as in Elm, and half of the code had them there. They are at the end because that is what most languages do, which is a goal of Rex, and because nested HTML is easier to read:

```rex
-- before
viewRepo repo =
    div [class "repo-card"]
        [ h2 [] [text repo.name]
        , div [class "meta"]
            [ span [] [text "Forks ${repo.forks}"]
            , span [] [text "Score ${repo.score}"]
            ]
        ]

-- after
viewRepo repo =
    div [class "repo-card"] [
        h2 [] [text repo.name],
        div [class "meta"] [
            span [] [text "Forks ${repo.forks}"],
            span [] [text "Score ${repo.score}"],
        ],
    ]
```

In a pattern, `[h|t]` has no spaces around the `|`.

## 4. Calls

If the last argument is in brackets, only that one is broken, and the rest stays in front of it:

```rex
-- before
page = Page { lang = "en", title = "GitHub Diamonds", head = [stylesheet "/static/style.css"], body = [mount browser start] }

-- after
page = Page {
    lang = "en",
    title = "GitHub Diamonds",
    head = [stylesheet "/static/style.css"],
    body = [mount browser start],
}
```

If that is not enough, or the last argument is something else, every argument gets a line:

```rex
-- before
viewSearch query =
    select [attr "aria-label" "Language", value query.language, onChange (\language -> Choose ({ query | language = language }))] (options query)

-- after
viewSearch query =
    select
        [
            attr "aria-label" "Language",
            value query.language,
            onChange (\language -> Choose ({ query | language = language })),
        ]
        (options query)
```

The first argument was still too long on a line of its own, so it is broken in turn. What is outside is always broken before what is inside.

A lambda that takes several lines and is the last argument loses its parentheses, as the conventions say:

```rex
-- before
names cards =
    List.map (\card ->
        "${card.id}: ${card.title}") cards

saved cards =
    cards |> List.map (\card ->
        "${card.id}: ${card.title}")

-- after
names cards =
    List.map
        (\card ->
            "${card.id}: ${card.title}"
        )
        cards

saved cards =
    cards |> List.map \card ->
        "${card.id}: ${card.title}"
```

These are the only parentheses that `rex fmt` ever removes. In the middle of a pipe they are needed, and stay.

## 5. Operators

A line starts with the operator, in the column in which the expression starts. All operators of the same level are broken together. If only the last operand takes several lines, as in `saved` above, what comes before it can stay in front of it. An operator inside of a line that starts with another one is indented by 4 from there.

```rex
-- before
order shown =
    String.split "<li id=\"" (shown ()) |> List.drop 1 |> List.map (String.take 1) |> List.filter (\id -> id != "") |> String.join ""

-- after
order shown =
    String.split "<li id=\"" (shown ())
    |> List.drop 1
    |> List.map (String.take 1)
    |> List.filter (\id -> id != "")
    |> String.join ""
```

That is how the pipes in the code are written today. `&&`, `++`, `==` and the others work the same way:

```rex
-- before
test "decode" =
    assert (decodeString int "3.14" == Err (DecodeError { path = [], message = "expected an Int but got a Float", value = JNum 3.14 }))

-- after
test "decode" =
    assert (
        decodeString int "3.14"
        == Err (DecodeError {
            path = [],
            message = "expected an Int but got a Float",
            value = JNum 3.14,
        })
    )
```

Parentheses around operators have lines of their own, like other brackets. Around a call, they stay with it: `Err (DecodeError {` and `})`.

## 6. Definitions, `let`, `if` and `match`

The body of a definition moves to the next line before anything in it is broken. It is indented by 4 from the name, also behind a `let`. A body that is only a list or a record is the exception: its bracket opens behind the `=`, as in the examples above.

These are the conventions from `CLAUDE.md`, which `rex fmt` then takes care of:

- The body of a `when` arm is always on the next line.
- An `if` stays on one line if it is on one and fits. Otherwise `then` and `else` end their lines, and the bodies are indented. A condition that is too long gets lines of its own between `if` and `then`.
- `in` starts a line. What comes after it stays there if it fits on one line, and otherwise starts in the next one, in the column of `in`.
- A `let` with one definition of one line stays as it is. Several in a row, or one with a longer body, become a block:

```rex
-- before
placed olds =
    let known = Map.fromList olds in
    let staying = longestRise olds in
    placeAll known staying

-- after
placed olds =
    let
        known = Map.fromList olds
        staying = longestRise olds
    in placeAll known staying
```

In a `test`, where a `let` has no `in`, each stays a `let` of its own. So the body is indented by 8 there, which is 4 from the name.

## 7. Types, signatures and imports

A signature is broken at its arrows, and constraints get a line of their own:

```rex
-- before
component : (Encode flags, Decode flags) => String -> (flags -> (model, Cmd msg)) -> (msg -> model -> (model, Cmd msg)) -> (model -> Html msg) -> Component flags

-- after
component :
    (Encode flags, Decode flags) =>
    String
    -> (flags -> (model, Cmd msg))
    -> (msg -> model -> (model, Cmd msg))
    -> (model -> Html msg)
    -> Component flags
```

A type with several constructors is on one line or has a line for each. A `|` before the first one goes away:

```rex
-- before
export type Json = JNull | JBool Bool | JStr String | JNum Float | JArr [Json] | JObj [(String, Json)] | JOther String

-- after
export type Json
    = JNull
    | JBool Bool
    | JStr String
    | JNum Float
    | JArr [Json]
    | JObj [(String, Json)]
    | JOther String
```

Imports are the exception to "a line for each", because some have 40 names. Their lines are filled:

```rex
-- before
import Html (Component, Html, attr, button, checked, class, component, div, htmlMap, hydrate, id, input, keyed, li, mount, node, on, onChange, onCheck)

-- after
import Html (
    Component, Html, attr, button, checked, class, component, div, htmlMap, hydrate, id, input,
    keyed, li, mount, node, on, onChange, onCheck,
)
```

## 8. Comments and blank lines

- A comment on a line of its own stays above what it stands above, with the same indentation.
- One that is further to the right than what comes after it belongs to what is above, and is indented by one step.
- A comment behind code stays behind it, after one space, and does not count for the 100 characters.
- A comment inside of brackets or a call means that these are on several lines.
- Blank lines stay, at most two after each other. None is added.

Imports without a blank line or a comment between them are sorted. Their names stay in order.

## 9. How it works

The syntax tree has no comments, no parentheses, and not how a number or a string was written. So `rex fmt` prints the **tokens** of the file, and the tree only says what belongs together and where a line can end. That way nothing can get lost that the tree does not know.

Each declaration is formatted on its own and parsed again. If it means something else, which would be a mistake in `rex fmt`, only that one stays as it was.

The tests format every example here, and every Rex file in the repository, also after its line breaks were changed at random. The program has to stay the same, all comments have to be there, and formatting it again must change nothing.
