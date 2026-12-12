-- expect:
--   true 3

import Std:IO (println)
import Std:List (length)
import Std:Random (randomInt, shuffle)

export
main _ =
    let
        n = randomInt 1 6
        _ = println "${n >= 1 && n <= 6} ${length (shuffle [1, 2, 3])}"
    in 0
