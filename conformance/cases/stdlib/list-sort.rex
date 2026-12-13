-- expect:
--   [1, 2, 3]
--   [a, b]
--   [3, 2, 1]
--   [(1, a), (1, b), (2, a)]
--   [Todo, Doing 1, Doing 2, Done]
--   [0.5, 1.0, NaN]

import Std:IO (println)
import Std:List (sort, sortBy)

type Column = Todo | Doing Int | Done

export
main _ =
    let
        _ = println "${sort [3, 1, 2]}"
        _ = println "${sort ["b", "a"]}"
        _ = println "${sortBy (\x -> -x) [1, 3, 2]}"
        _ = println "${sort [(2, "a"), (1, "b"), (1, "a")]}"
        _ = println "${sort [Done, Doing 2, Todo, Doing 1]}"
        _ = println "${sort [0.0 / 0.0, 1.0, 0.5]}"
    in 0
