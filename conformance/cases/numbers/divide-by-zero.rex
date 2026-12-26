-- expect:
--   before
-- fails:
--   error: division by zero (line 8)

import Std:IO (println)

divide a b = a / b

export
main _ =
    let
        _ = println "before"
        _ = println "${divide 1 0}"
    in 0
