-- The zero is known when the program is compiled, but what is divided is not.
-- expect:
--   before
-- fails:
--   error: division by zero (line 9)

import Std:IO (println)

divided n = n / 0

export
main _ =
    let
        _ = println "before"
        _ = println "${divided 5}"
    in 0
