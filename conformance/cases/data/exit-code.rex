-- The result of main is the exit code, and what it prints comes out completely.
-- expect:
--   done
-- exit: 7

import Std:IO (println)

export
main _ =
    let _ = println "done"
    in 7
