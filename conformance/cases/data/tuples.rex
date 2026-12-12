-- expect:
--   3 b true
--   5
--   true false

import Std:IO (println)

export
main _ =
    let
        (a, b) = (3, "b")
        (_, _, c) = (1, 2, true)
        _ = println "${a} ${b} ${c}"
        (p, (q, r)) = (1, (2, 2))
        _ = println "${p + q + r}"
        _ = println "${(1, "a") == (1, "a")} ${(1, "a") == (1, "b")}"
    in 0
