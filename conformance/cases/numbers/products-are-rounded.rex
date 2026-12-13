-- A product is rounded before something is added to it, whatever the processor could do in one
-- step.
-- expect:
--   0.0 0.0 0.0
--   0.0 0.0
--   0.0 0.0
--   [0.0, 0.0] 0.0
--   1.0000000000000002 1.0

import Std:IO (println)
import Std:List (foldl, map)

plus : Float -> Float -> Float
plus x y = x * x + y * x

minus : Float -> Float -> Float
minus x y = x * y - y * x

-- of any number
square x y = x * x + y * x

-- with names for the steps
steps : Float -> Float -> Float
steps x y =
    let
        a = x * x
        b = y * x
    in a + b

dot pairs = foldl (\sum p -> sum + product p) 0.0 pairs

product p =
    match p
        when (a, b) ->
            a * b

type Vector = { x : Float, y : Float }

cross a b = a.x * b.y - a.y * b.x

sum3 : Float -> Float -> Float -> Float
sum3 a b c = a * b + c

third : Float
third = 1.0 / 3.0

export
main _ =
    let
        _ = println "${plus 0.1 (-0.1)} ${minus 0.1 0.3} ${square 0.1 (-0.1)}"
        _ = println "${steps 0.1 (-0.1)} ${dot [(0.1, 0.1), (-0.1, 0.1)]}"
        _ = println "${0.1 * 0.1 - 0.010000000000000002} ${cross (Vector 0.1 0.3) (Vector 0.1 0.3)}"
        _ = println "${map (\x -> x * x + (-x) * x) [0.1, 0.3]} ${sum3 0.1 0.1 (-0.010000000000000002)}"
        _ = println "${sum3 1.0000000000000002 1.0 0.0} ${sum3 third 3.0 0.0}"
    in 0
