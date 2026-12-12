-- expect:
--   5
--   6

import Std:IO (println)

export
main _ =
    let
        x = println 5
        _ = println "${x + 1}"
    in 0
