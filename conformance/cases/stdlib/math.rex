-- expect:
--   1.5 3 -2
--   4.0 8.0 2.5

import Std:IO (println)
import Std:Math (abs, round, floor, sqrt, pow, min)

export
main _ =
    let
        negative = 0.0 - 1.5
        _ = println "${abs negative} ${round 2.6} ${floor negative}"
        _ = println "${sqrt 16.0} ${pow 2.0 3.0} ${min 2.5 3.0}"
    in 0
