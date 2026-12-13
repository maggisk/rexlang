-- expect:
--   42

import Std:IO (println)
import Std:Process (Pid, spawn, send, receive, call)

type Msg = Number Int | Get (Pid Int)

number msg =
    match msg
        when Number n ->
            n
        when Get _ ->
            0

export
main _ =
    let
        pid = spawn \me ->
            let
                first = number (receive me)
                next =
                    if first > 0 then
                        number (receive me)
                    else
                        0
            in
            match receive me
                when Get reply ->
                    send reply next
                when Number _ ->
                    ()
        _ = send pid (Number 1)
        _ = send pid (Number 42)
        _ = println "${call pid Get}"
    in 0
