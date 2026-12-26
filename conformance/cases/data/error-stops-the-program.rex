-- expect:
--   before
-- fails:
--   error: out of cheese (line 11)

import Std:IO (println)

export
main _ =
    let _ = println "before"
    in error "out of cheese"
