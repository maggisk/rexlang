-- expect:
--   2
--   3

import Std:IO (println)

one _ =
    let rec
        x = 1
        and f = \n -> if n == 0 then x else f (n - 1)
    in f 3 + 1

two _ =
    let rec
        f = \n -> if n == 0 then x + y else f (n - 1)
        and x = 1
        and y = 2
    in f 3

export
main _ =
    let
        _ = println "${one ()}"
        _ = println "${two ()}"
    in 0
