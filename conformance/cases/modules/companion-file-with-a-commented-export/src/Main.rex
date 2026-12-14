-- A line that somebody has commented out in a companion file does not hide what comes after it.
-- expect:
--   4 6

import Std:IO (println)
import Host (draw, twice)

export
main _ =
    let _ = println "${draw 3} ${twice 3}"
    in 0
