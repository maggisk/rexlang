-- Constants are worked out before main starts, and one that fails ends the program. None after it is worked out.
-- expect:
--   first
-- fails:
--   error: second (line 11)

import Std:IO (println)

_ = println "first"
second : Int
second = error "second"
_ = println "${second}"

export
main _ =
    let _ = println "main"
    in 0
