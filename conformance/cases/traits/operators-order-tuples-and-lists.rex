-- expect:
--   true true false
--   true false true

import Std:IO (println)

export
main _ =
    let
        _ = println "${(1, 2) < (2, 3)} ${(1, 2) < (1, 3)} ${(2, 1) < (1, 2)}"
        _ = println "${[1] < [2]} ${[3] < [2, 3]} ${[1, 2] >= [1]}"
    in 0
