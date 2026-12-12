-- Constructors order as declared, then by what they carry.
-- expect:
--   LT GT
--   [Todo, Doing 1, Doing 2, Done]

import Std:IO (println)
import Std:List (sort)

type Column = Todo | Doing Int | Done

export
main _ =
    let
        _ = println "${compare Todo Done} ${compare (Doing 2) (Doing 1)}"
        _ = println "${sort [Done, Doing 2, Todo, Doing 1]}"
    in 0
