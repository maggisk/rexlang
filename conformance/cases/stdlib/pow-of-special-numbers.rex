-- expect:
--   1.0 1.0 1.0 NaN
--   Infinity -Infinity 0.0 NaN

import Std:IO (println)
import Std:Math (pow)

export
main _ =
    let
        nan = 0.0 / 0.0
        infinite = 1.0 / 0.0
        _ = println "${pow 1.0 nan} ${pow (-1.0) infinite} ${pow nan 0.0} ${pow nan 1.0}"
        _ = println "${pow 0.0 (-1.0)} ${pow (-0.0) (-1.0)} ${pow 0.5 infinite} ${pow (-8.0) 0.5}"
    in 0
