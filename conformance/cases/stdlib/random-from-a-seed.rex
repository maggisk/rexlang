-- A seed gives the same numbers everywhere.
-- expect:
--   [2, 59, 73, 49, 97]

import Std:IO (println)
import Std:Random (rngMake, rngInt, rngList)

export
main _ =
    let
        (numbers, _) = rngList 5 (rngInt 0 100) (rngMake 42)
        _ = println "${numbers}"
    in 0
