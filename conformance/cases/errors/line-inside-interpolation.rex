-- The error shows the line the mistake is on.
-- rejects:
--   undefinedThing
--   println "hello ${undefinedThing}"

import Std:IO (println)

export
main _ =
    let _ = println "hello ${undefinedThing}"
    in 0
