-- The program ends when main returns, also if actors still have something to do.
-- expect:
--   done
-- exit: 4
-- timeout: 5s

import Std:IO (println)
import Std:Process (Pid, spawn, receive, receiveTimeout, send, call)

export
main _ =
    let
        _ = spawn \me ->
            let _ = receiveTimeout me 60000
            in println "too late"
        _ = spawn \me ->
            let rec loop n =
                let
                    _ = send me n
                    last = receive me
                in loop (last + 1)
            in loop 0
        busy = spawn \me -> send (receive me) "done"
        _ = println (call busy (\reply -> reply))
    in 4
