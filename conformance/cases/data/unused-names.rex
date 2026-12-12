-- Unused names are no error.
-- expect:
--   3 2

import Std:IO (println)
import Std:Maybe (Just, Nothing)

second m =
    match m
        when Just n ->
            let
                a = n
                b = 2
            in b
        when Nothing ->
            0

export
main _ =
    let
        unused = 5
        used = 3
        _ = println "${used} ${second (Just 1)}"
    in 0
