-- expect:
--   3 4

import Std:IO (println)
import Limits (low, high)

export
main _ =
    let _ = println "${low} ${high}"
    in 0
