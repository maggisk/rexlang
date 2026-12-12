-- expect:
--   LT 1
--   GT a

import Std:IO (println)

smaller : Ord a => a -> a -> a
smaller x y =
    match compare x y
        when GT ->
            y
        when _ ->
            x

export
main _ =
    let
        _ = println "${compare 1 2} ${smaller 1 2}"
        _ = println "${compare "b" "a"} ${smaller "b" "a"}"
    in 0
