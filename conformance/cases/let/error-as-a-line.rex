-- error can be a line. Nothing after it runs.
-- expect:
--   before
-- fails:
--   error: stop (line 13)

import Std:IO (println)

export
main _ =
    let
        println "before"
        error "stop"
        println "after"
    in 0
