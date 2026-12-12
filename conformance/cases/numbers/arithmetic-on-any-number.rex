-- A function that works on any number follows the type of its arguments, for
-- every operator. Division is in types/num-polymorphic-division.
-- expect:
--   7 3 10 -5
--   7.75 2.75 13.125 -5.25
--   [-1, 2]
--   [-1.5, 2.25]
--   -3 -0.5

import Std:IO (println)
import Std:List (map)

add a b = a + b

subtract a b = a - b

multiply a b = a * b

negate a = -a

flip = map negate

export
main _ =
    let
        _ = println "${add 5 2} ${subtract 5 2} ${multiply 5 2} ${negate 5}"
        _ = println "${add 5.25 2.5} ${subtract 5.25 2.5} ${multiply 5.25 2.5} ${negate 5.25}"
        _ = println "${flip [1, -2]}"
        _ = println "${flip [1.5, -2.25]}"
        _ = println "${-(1 + 2)} ${-(0.25 + 0.25)}"
    in 0
