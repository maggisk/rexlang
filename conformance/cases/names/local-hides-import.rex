-- A parameter, let, lambda parameter or pattern variable hides an imported
-- name, as any inner name hides an outer one.
-- expect:
--   42
--   5
--   7
--   9
--   3

import Std:IO (println)
import Std:List (length, map, filter, take)
import Std:Maybe (Just, Nothing)

parameter length = length + 1

export
main _ =
    let
        _ = println "${parameter 41}"
        map = 4
        _ = println "${map + 1}"
        _ = println "${(\filter -> filter + 1) 6}"
        _ = match Just 8
            when Just take ->
                println "${take + 1}"
            when Nothing ->
                println "nothing"
        _ = println "${length [1, 2, 3]}"
    in 0
