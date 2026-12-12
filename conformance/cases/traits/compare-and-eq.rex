-- expect:
--   LT GT EQ
--   LT LT LT
--   true false true

import Std:IO (println)

export
main _ =
    let
        _ = println "${compare 1 2} ${compare 2 1} ${compare 1 1}"
        _ = println "${compare "a" "b"} ${compare 1.0 1.5} ${compare false true}"
        _ = println "${eq 1 1} ${eq "a" "b"} ${eq true true}"
    in 0
