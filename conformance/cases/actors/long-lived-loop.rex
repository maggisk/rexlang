-- The time per message does not grow with the number of messages handled.
-- expect:
--   30000
-- timeout: 4s

import Std:IO (println)
import Std:Process (Pid, spawn, send, receive, call)

type Msg = Inc | Get (Pid Int)

counter me =
    let rec loop n =
            match receive me
                when Inc ->
                    loop (n + 1)
                when Get reply ->
                    send reply n
    in loop 0

fill pid n =
    if n == 0 then
        ()
    else
        let _ = send pid Inc
        in fill pid (n - 1)

export
main _ =
    let
        pid = spawn counter
        _ = fill pid 30000
        _ = println "${call pid Get}"
    in 0
