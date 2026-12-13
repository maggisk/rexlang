-- A Float can be -0.0, but an Int has only one zero. So what is made of an Int is never -0.0,
-- and abs of -0.0 is 0.0.
-- expect:
--   0.0 0.0 0.0 0.0 0.0
--   0.0 0.0 0.0
--   0.0 0.0 2.5 2.5 NaN Infinity 0 3
--   Infinity -Infinity

import Std:IO (println)
import Std:Math (toFloat, fromInt, round, truncate, abs)

negated : Int -> Float
negated n = fromInt (-n)

converted : Num a => Int -> a
converted n = fromInt (n * -3)

export
main _ =
    let
        zero = 0.0
        _ = println "${toFloat (round (-0.04 * 10.0)) / 10.0} ${toFloat (-4 % 2)} ${toFloat (-1 / 2)} ${toFloat (0 * -3)} ${toFloat (truncate (-0.5))}"
        _ = println "${negated 0} ${converted 0 + -zero} ${converted 0 * 1.0}"
        _ = println "${abs zero} ${abs (-zero)} ${abs 2.5} ${abs (-2.5)} ${abs (zero / zero)} ${abs (-1.0 / zero)} ${abs 0} ${abs (-3)}"
        _ = println "${1.0 / abs (-zero)} ${1.0 / -zero}"
    in 0
