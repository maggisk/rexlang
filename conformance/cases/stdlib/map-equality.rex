-- Two maps with the same entries are equal, whatever order they were added in.
-- expect:
--   true false

import Std:IO (println)
import Std:Map as M

export
main _ =
    let
        ab = M.fromList [(1, "a"), (2, "b")]
        ba = M.fromList [(2, "b"), (1, "a")]
        _ = println "${ab == ba} ${ab == M.fromList [(1, "a")]}"
    in 0
