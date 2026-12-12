-- expect:
--   [1, 2, 3]
--   [a, b]
--   [3, 2, 1]
--   [(1, a), (1, b), (2, a)]

import Std:IO (println)
import Std:List (sort, sortBy)

export
main _ =
    let
        _ = println "${sort [3, 1, 2]}"
        _ = println "${sort ["b", "a"]}"
        _ = println "${sortBy (\x -> -x) [1, 3, 2]}"
        _ = println "${sort [(2, "a"), (1, "b"), (1, "a")]}"
    in 0
