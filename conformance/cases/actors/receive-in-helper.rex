-- expect:
--   3

import Std:IO (println)
import Std:Process (Pid, spawn, send, receive, call)

type Msg = Number Int | Get (Pid Int)

number me =
    match receive me
        when Number n ->
            n
        when Get _ ->
            0

export
main _ =
    let
        pid = spawn \me ->
            let total = number me + number me
            in
            match receive me
                when Get reply ->
                    send reply total
                when Number _ ->
                    ()
        _ = send pid (Number 1)
        _ = send pid (Number 2)
        _ = println "${call pid Get}"
    in 0
