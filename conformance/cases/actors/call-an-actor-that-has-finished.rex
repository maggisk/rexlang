-- expect:
--   before
-- fails:
--   error: call got no answer, because the actor has ended

import Std:IO (println)
import Std:Process (spawn, call)

export
main _ =
    let
        pid = spawn \_ -> ()
        _ = println "before"
        _ = println "${1 + call pid (\reply -> reply)}"
    in 0
