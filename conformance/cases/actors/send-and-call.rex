-- expect:
--   2

import Std:IO (println)
import Std:Process (Pid, spawn, send, receive, call)

type Msg = Inc | Get (Pid Int)

counter me =
    let rec loop n =
            match receive me
                when Inc ->
                    loop (n + 1)
                when Get reply ->
                    let _ = send reply n
                    in loop n
    in loop 0

export
main _ =
    let
        pid = spawn counter
        _ = send pid Inc
        _ = send pid Inc
        _ = println "${call pid Get}"
    in 0
