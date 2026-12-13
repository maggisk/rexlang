-- A local function can need one trait for its own type and another one from the function
-- around it.
-- expect:
--   1 b 1 1 1 (1, 1)
--   [1] [b] [1]
--   [b, a] [2, 1]
--   1 2 | a b .
--   yes yes

import Std:IO (println)
import Std:List as L

describe x =
    let
        with y = show x ++ " " ++ show y
    in with "b" ++ " " ++ with x ++ " " ++ with (x, x)

-- a value that keeps a constraint
lists x =
    let wrap = wrapped "["
    in wrap x ++ " " ++ wrap "b" ++ " " ++ wrapped "[" x

wrapped start y = start ++ show y ++ "]"

down xs =
    let
        later a b = compare b a
        place y acc =
            match acc
                when [z] ->
                    if later y z == LT then [y, z] else [z, y]
                when _ ->
                    [y]
        sorted ys = L.foldl (\acc y -> place y acc) [] ys
    in sorted xs

-- functions inside of functions, which use each other
both x y =
    let rec
        walk n text =
            if n == 0 then
                text
            else
                step n (text ++ show x ++ " ")
        and step n text =
            walk (n - 1) (text ++ show y ++ " ")
    in walk 1 ""

same x y =
    let check a b = if eq a b && eq x x then "yes" else "no"
    in check x y ++ " " ++ check [1] [1]

export
main _ =
    let
        _ = println (describe 1)
        _ = println (lists 1)
        _ = println (show (down ["a", "b"]) ++ " " ++ show (down [1, 2]))
        _ = println (both 1 2 ++ "| " ++ both "a" "b" ++ ".")
        _ = println (same 1 1)
    in 0
