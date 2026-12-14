-- expect:
--   before
-- fails:
--   error: modulo by zero

import Std:IO (println)

modulo a b = a % b

export
main _ =
    let
        _ = println "before"
        _ = println "${modulo 1 0}"
    in 0
