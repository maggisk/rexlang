-- If main waits for an answer that cannot come any more, it fails. Timers count: the first call has to wait
-- for one.
-- expect:
--   in time
-- fails:
--   error: call waits for an answer that cannot come, because everything else waits too

import Std:IO (println)
import Std:Process (Pid, spawn, send, receive, receiveTimeout, call)

-- keeps what it gets, and answers nobody
sink : Pid (Pid ())
sink = spawn \me ->
    let rec loop kept = loop (receive me :: kept)
    in loop []

export
main _ =
    let
        late = spawn \me ->
            let
                reply = receive me
                _ = receiveTimeout me 150
            in send reply "in time"
        _ = println (call late (\reply -> reply))
        middle = spawn \me ->
            let
                reply = receive me
                _ = call sink (\mine -> mine)
            in send reply "never"
        _ = println (call middle (\reply -> reply))
    in 0
