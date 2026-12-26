-- call cannot get an answer any more, so it stops the caller too.
-- expect:
--   before
-- fails:
--   in an actor: error: boom (line 16)
--   error: call got no answer, because the actor has ended

import Std:IO (println)
import Std:Process (spawn, send, receive, call)

export
main _ =
    let
        pid = spawn \me ->
            let reply = receive me
            in send reply (1 + error "boom")
        _ = println "before"
        _ = println "${call pid (\reply -> reply)}"
    in 0
