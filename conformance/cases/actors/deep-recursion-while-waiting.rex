-- Waiting at the bottom of a deep recursion works, and takes no longer for being there.
-- expect:
--   5000050000
--   100000

import Std:IO (println)
import Std:Process (Pid, spawn, send, receive, call)

idle : Pid ()
idle = spawn \me ->
    let rec loop _ =
        let _ = receive me
        in loop ()
    in loop ()

-- each of the calls waits for one message
sumOf me n =
    if n == 0 then
        0
    else
        let
            _ = send me n
            first = receive me
        in first + sumOf me (n - 1)

-- the last call waits for all of them
below me n =
    if n == 0 then
        count me 0
    else
        below me (n - 1) + 0

count me n =
    if n == 100000 then
        n
    else
        let
            _ = send me n
            _ = receive me
        in count me (n + 1)

inActor f =
    call idle \reply ->
        let _ = spawn \me -> send reply (f me)
        in ()

export
main _ =
    let
        _ = println "${inActor (\me -> sumOf me 100000)}"
        _ = println "${inActor (\me -> below me 100000)}"
    in 0
