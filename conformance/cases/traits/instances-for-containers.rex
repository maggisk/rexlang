-- expect:
--   [Just 1, Nothing]
--   true false
--   LT GT

import Std:IO (println)
import Std:Maybe (Just, Nothing)

export
main _ =
    let
        _ = println (show [Just 1, Nothing])
        _ = println "${eq [(1, "a")] [(1, "a")]} ${eq (Just [1]) (Just [2])}"
        _ = println "${compare [1, 2] [1, 3]} ${compare (2, "a") (1, "b")}"
    in 0
