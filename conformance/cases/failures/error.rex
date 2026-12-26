-- expect:
--   before
-- fails:
--   error: boom (line 12)

import Std:IO (println)

export
main _ =
    let
        _ = println "before"
        _ = if 1 + error "boom" > 0 then println "after" else println "never"
    in 0
