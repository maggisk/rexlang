-- What rex fmt leaves as it is.
import Html (
    Component, Html, attr, button, checked, class, component, div, htmlMap, hydrate, id, input,
    keyed, li,
)
import Std:Json.Decode as D
import tearex:Router (Get)

-- | A type.
export type Shape
    = Circle Float -- a radius
    | Square Float
    -- Both sides
    | Rect Float Float

export opaque type Email = Email String
type Small = A | B Int
type alias Pair a b = (a, b)
type Empty = {}

external type Ref a
external now : () -> Int

export platform width : Int


export trait Priced a where
    cost : a -> Int

    name : Show b => a -> b -> String

impl Priced (Maybe a) where
    cost item = 1

    name _ _ =
        "none"

export
area : Shape -> Float
area shape =
    match shape
        -- round
        when Circle r ->
            r * r * 3.14

        when Square a
            | Rect a _ ->
            a
        when _ ->
            0.0

let (low, high) = (1, 100)

short x = if x < -1 then - -x else x - 1

first list =
    match list
        when [h|_] ->
            h
        when [] ->
            0

hex = 0xFF + 1_000

text = """
  a
    b ${ x   +  1 }
"""

rules =
    let
        f : Int -> Int
        f x = x + 1

        -- why
        Task { name = n } <- find f
        println n
        go x =
            match x
                when 1 ->
                    2
                when _ ->
                    f x
    in
    n
    |> map (\(a, b) -> a.x.y + (g b).z)
    |> filter \x ->
        x > 1

count n =
    let rec go acc n = if n == 0 then acc else go (acc + 1) (n - 1)
    in go 0 n

even n =
    let rec
        even n =
            n == 0
            || odd (n - 1)
    and
        odd n = n != 0 && even (n - 1)
    in even n

pick a b =
    if a > b then
        A.Point { x = 1, y = 2 }
    else if a == b then
        { p | x.y = 3 }
    else
        Card:show a

long a b =
    if
        first a
        && second b
    then
        1
    else
        2

list = [
    1,
    if a then
        1
    else
        2,
    \x ->
        x + 1,
    Point {
        x = 1,
        y =
            f
                1
                2,
    },
]

test "all" =
    import Std:Map as M
    let view n =
            div [] [
                text n,
            ]
    let xs = [
        1,
        2,
    ]
    assert (view 1 == xs)
    -- one more
    assert (
        view 1
        == xs
    )
    let y = 1
    in println y
    -- the end
-- more

export list, first
-- the end of the file
