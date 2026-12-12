-- rejects:
--   undefinedThing
-- shows:
--   println "hello ${undefinedThing}"

import Std:IO (println)

export
main _ =
    let _ = println "hello ${undefinedThing}"
    in 0
