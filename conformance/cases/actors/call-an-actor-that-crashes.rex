-- call cannot get an answer any more, so it stops the caller too.
-- expect:
--   before
-- fails:
--   actor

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
