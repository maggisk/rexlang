-- expect:
--   1/b
--   true/2
--   1.0/[true]

import Std:IO (println)

pair x y = show x ++ "/" ++ show y

export
main _ =
    let
        _ = println (pair 1 "b")
        _ = println (pair true 2)
        _ = println (pair 1.0 [true])
    in 0
