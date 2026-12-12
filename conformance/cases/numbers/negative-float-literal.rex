-- expect:
--   -1.5 -0.5

import Std:IO (println)

export
main _ =
    let
        half = 0.5
        _ = println "${-1.5} ${-half}"
    in 0
