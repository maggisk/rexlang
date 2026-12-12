-- expect:
--   3 -3 -4
--   2 -2

import Std:IO (println)
import Std:Math (round)

negative x = 0.0 - x

export
main _ =
    let
        _ = println "${round 2.5} ${round (negative 2.5)} ${round (negative 3.5)}"
        _ = println "${round 2.4} ${round (negative 2.4)}"
    in 0
