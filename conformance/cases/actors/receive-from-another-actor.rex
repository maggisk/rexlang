-- A pid says what its own mailbox contains. Reading the caller's mailbox instead
-- would take whatever is there for an Int.
-- expect:
--   start
-- fails:
--   its own

import Std:IO (println)
import Std:Process (Pid, spawn, receive)

numbers : Pid Int
numbers = spawn \_ -> ()

export
main _ =
    let
        _ = println "start"
        _ = println "${receive numbers + 1}"
    in 0
