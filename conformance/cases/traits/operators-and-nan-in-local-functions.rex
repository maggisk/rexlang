-- In a function for any type, < says what compare says: NaN is equal to itself and comes last. That is
-- so for a local function too, whether it is used with one type or with several.
-- expect:
--   false false true true
--   true false true false
--   false true false true
--   false false true true | true false true false | false true false true
--   true false true false
--   1.0 1.0 1.0
--   [1.0, 2.5, NaN] [1.0, 2.5, NaN]
--   true false | false false
--   true true false false

import Std:IO (println)
import Std:List (foldl)

nan = 0.0 / 0.0

-- between two Floats, NaN is not smaller, larger or equal
known a b =
    let direct c = c + 0.0 < b
    in direct a

insert : (a -> a -> Bool) -> [a] -> a -> [a]
insert before xs x =
    match xs
        when [y|rest] ->
            if before y x then
                y :: insert before rest x
            else
                x :: xs
        when [] ->
            [x]

export
main _ =
    let
        once a b = "${a < b} ${a > b} ${a <= b} ${a >= b}"
        _ = println (once nan nan)
    in
    let
        once a b = "${a < b} ${a > b} ${a <= b} ${a >= b}"
        _ = println (once 1.0 nan)
    in
    let
        once a b = "${a < b} ${a > b} ${a <= b} ${a >= b}"
        _ = println (once nan 1.0)
        twice a b = "${a < b} ${a > b} ${a <= b} ${a >= b}"
        _ = twice 1 2
        _ = println "${twice nan nan} | ${twice 1.0 nan} | ${twice nan 1.0}"
        inner a b = a < b
        through a b = "${inner a b} ${inner b a} ${not (inner b a)} ${not (inner a b)}"
        _ = println (through 1.0 nan)
        least a b = if a <= b then a else b
        least2 a b = if a > b then b else a
        _ = least2 "a" "b"
        _ = println "${least 1.0 nan} ${least nan 1.0} ${least2 nan 1.0}"
        before a b = a < b
        before2 a b = a < b
        _ = before2 "a" "b"
        _ = println "${foldl (insert before) [] [2.5, nan, 1.0]} ${foldl (insert before2) [] [2.5, nan, 1.0]}"
        listed a b = [a] < [b]
        _ = println "${listed 1.0 nan} ${listed nan nan} | ${known 1.0 nan} ${known nan 1.0}"
        equal a b = a == b
        different a b = a != b
        _ = println "${different nan nan} ${different 1.0 nan} ${equal nan nan} ${equal 1.0 nan}"
    in 0
