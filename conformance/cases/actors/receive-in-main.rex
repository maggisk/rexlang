-- main has no mailbox, so receiveTimeout in it fails too, also if it would not have to wait.
-- fails:
--   error: receiveTimeout got the pid of another actor. Only an actor itself can take messages out of its mailbox

import Std:IO (println)
import Std:Process (Pid, spawn, send, receive, receiveTimeout)

export
main _ =
    let
        pid = spawn \me ->
            let _ = receive me
            in receive me
        _ = send pid 1
        _ = println "${receiveTimeout pid 0}"
    in 0
