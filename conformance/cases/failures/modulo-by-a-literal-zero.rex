-- expect:
--   start
-- fails:
--   error: modulo by zero (line 9)

import Std:IO (println)

rest : Int -> Int
rest n = n % 0

export
main _ =
    let
        _ = println "start"
        _ = println "${rest 7}"
    in 0
