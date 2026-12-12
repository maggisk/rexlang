-- main gets the command line arguments as a list.
-- expect:
--   []

import Std:IO (println)

export
main args =
    let _ = println "${args}"
    in 0
