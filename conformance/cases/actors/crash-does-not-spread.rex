-- A crash ends that actor only.
-- may log:
--   in an actor: error: boom (line 15)
-- expect:
--   7

import Std:IO (println)
import Std:Process (spawn, send, receive, call)

export
main _ =
    let
        bad = spawn \me ->
            let _ = receive me
            in error "boom"
        _ = send bad 1
        good = spawn \me ->
            let reply = receive me
            in send reply 7
        _ = println "${call good (\reply -> reply)}"
    in 0
