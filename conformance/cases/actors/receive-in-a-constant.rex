-- The same goes for constants. Then main does not start.
-- fails:
--   error: receive got the pid of another actor. Only an actor itself can take messages out of its mailbox

import Std:IO (println)
import Std:Process (Pid, spawn, receive)

numbers : Pid Int
numbers = spawn \_ -> ()

first = receive numbers

export
main _ =
    let _ = println "${first}"
    in 0
