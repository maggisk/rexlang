-- expect:
--   before
-- fails:
--   error: out of cheese

import Std:IO (println)

export
main _ =
    let _ = println "before"
    in error "out of cheese"
