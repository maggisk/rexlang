-- expect:
--   [(1, a), (2, b), (3, c)]
--   Just a Nothing 3
--   [(a, 2), (z, 1)]

import Std:IO (println)
import Std:Map as M

export
main _ =
    let
        m = M.fromList [(3, "c"), (1, "a"), (2, "b")]
        _ = println "${M.toList m}"
        _ = println "${M.lookup 1 m} ${M.lookup 9 m} ${M.size m}"
        _ = println "${M.toList (M.fromList [("z", 1), ("a", 2)])}"
    in 0
