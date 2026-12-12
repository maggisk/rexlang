-- expect:
--   2 2.5
--   1 1.5
--   3 3.5

import Std:IO (println)
import Std:Math (abs, min, max, clamp)

export
main _ =
    let
        _ = println "${abs (-2)} ${abs (-2.5)}"
        _ = println "${min 1 2} ${min 1.5 2.5}"
        _ = println "${max 1 (clamp 3 5 2)} ${max 1.5 (clamp 3.5 5.5 2.5)}"
    in 0
