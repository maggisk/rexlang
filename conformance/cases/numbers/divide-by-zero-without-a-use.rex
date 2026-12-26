-- Every step of a program runs, also if nothing uses its result.
-- expect:
--   before
-- fails:
--   error: division by zero (line 10)

import Std:IO (println)

half n =
    let unused = 1 / n
    in 2

export
main _ =
    let
        _ = println "before"
        x = half 0
        _ = println "after ${x}"
    in 0
