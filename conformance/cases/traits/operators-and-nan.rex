-- With NaN all comparisons of Floats are false but !=. compare has to give an answer: NaN is
-- equal to itself and comes last. That is also what < and the like say if they use it: in a
-- function for any type, and for a value with a NaN in it.
-- expect:
--   false true false false false false
--   false true false false false false
--   false true false false true true
--   false true true false true false
--   EQ GT LT EQ
--   false true false false
--   [-Infinity, -1.0, 0.0, 2.5, Infinity, NaN, NaN]
--   true true EQ false false
--   true EQ

import Std:IO (println)
import Std:List (foldl)

type Point = { x : Float }

infinity = 1.0 / 0.0

nan = infinity - infinity

each : Float -> Float -> String
each x y =
    "${x == y} ${x != y} ${x < y} ${x > y} ${x <= y} ${x >= y}"

general x y =
    "${x == y} ${x != y} ${x < y} ${x > y} ${x <= y} ${x >= y}"

insert x xs =
    match xs
        when [first|rest] ->
            if compare first x == LT then
                first :: insert x rest
            else
                x :: xs
        when [] ->
            [x]

export
main _ =
    let
        _ = println (each nan nan)
        _ = println "${nan == 1.0} ${nan != 1.0} ${nan < 1.0} ${1.0 > nan} ${1.0 <= nan} ${nan >= 1.0}"
        _ = println (general nan nan)
        _ = println (general [1.0] [nan])
        _ = println "${compare nan nan} ${compare nan infinity} ${compare 1.0 nan} ${compare 0.0 (-0.0)}"
        _ = println "${Point nan == Point nan} ${Point nan != Point nan} ${[nan] == [nan]} ${(1, nan) < (1, nan)}"
        _ = println "${foldl (\xs x -> insert x xs) [] [nan, 2.5, infinity, 0.0, nan, -1.0, -infinity]}"
        _ = println "${0.0 == -0.0} ${Point 0.0 == Point (-0.0)} ${compare (Point 0.0) (Point (-0.0))} ${0.0 < -0.0} ${0.0 > -0.0}"
        _ = println "${0.0 <= -0.0} ${compare 0.0 (-0.0)}"
    in 0
