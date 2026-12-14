-- tryCall only catches the end of the actor.
-- fails:
--   error: tryCall waits for an answer that cannot come, because everything else waits too

import Std:IO (println)
import Std:Process (Pid, spawn, receive, tryCall)

export
main _ =
    let
        pid = spawn \me ->
            let first = receive me
            in receive me
        _ = println "${tryCall pid (\reply -> reply)}"
    in 0
