-- Signatures of local definitions: in the line above, as at the top level

import Std:List (map)

area width height =
    let
        double : Int -> Int
        double n = n * 2
        margin : Int
        margin = 1
    in double (width + margin) * double (height + margin)

-- For let rec, and after and, both lines stand below
parity n =
    let rec
        even : Int -> String
        even n = if n == 0 then "even" else odd (n - 1)
    and
        odd : Int -> String
        odd n = if n == 0 then "odd" else even (n - 1)
    in even n

-- a and b are the types that the signature of pairs talks about
pairs : a -> [b] -> [(a, b)]
pairs x ys =
    let
        with : b -> (a, b)
        with y = (x, y)
    in map with ys

-- Here, c is a type variable of its own, so wrap works for all types
wrapAll : a -> ([a], [String])
wrapAll x =
    let
        wrap : c -> [c]
        wrap y = [y]
    in (wrap x, wrap "text")

test "functions and constants" =
    assert (area 1 2 == 24)

test "let rec" =
    assert (parity 7 == "odd")

test "type variables of the signature around it" =
    assert (pairs "x" [1, 2] == [("x", 1), ("x", 2)])

test "type variables of its own" =
    assert (wrapAll 1 == ([1], ["text"]))

test "in a test" =
    let
        same : a -> a
        same x = x
    in assert (same 1 == 1 && same "a" == "a")
