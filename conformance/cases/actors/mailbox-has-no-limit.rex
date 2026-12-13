-- Sending never blocks, however many messages are unread. counter only starts
-- reading when the gate opens, after all messages are sent.
-- expect:
--   sent
--   2000

import Std:IO (println)
import Std:Process (Pid, spawn, send, receive, call)

type GateMsg = Wait (Pid ()) | Open

type CounterMsg = Inc | Get (Pid Int)

gate me =
    match (receive me, receive me)
        when (Wait waiting, _) ->
            send waiting ()
        when (_, Wait waiting) ->
            send waiting ()
        when _ ->
            ()

counter theGate me =
    let _ = call theGate Wait
    in let rec loop n =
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
        theGate = spawn gate
        pid = spawn (counter theGate)
        _ = fill pid 1000
        _ = fill pid 1000
        _ = println "sent"
        _ = send theGate Open
        _ = println "${call pid Get}"
    in 0
