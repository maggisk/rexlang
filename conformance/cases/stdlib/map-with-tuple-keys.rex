-- expect:
--   [((0, z), 3), ((1, a), 2), ((1, b), 1)]
--   Just 2

import Std:IO (println)
import Std:Map as M

export
main _ =
    let
        m = M.fromList [((1, "b"), 1), ((1, "a"), 2), ((0, "z"), 3)]
        _ = println "${M.toList m}"
        _ = println "${M.lookup (1, "a") m}"
    in 0
