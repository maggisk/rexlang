-- A constant can ask an actor, also one that needs some time. The constants after it, and main, come later.
-- expect:
--   first
--   42
--   second 43
--   [44, 44]
--   main 43

import Std:IO (println)
import Std:List (map)
import Std:Process (Pid, spawn, send, receive, receiveTimeout, call)

_ = println "first"

slow : Pid (Int, Pid Int)
slow = spawn \me ->
    let rec loop _ =
        match receive me
            when (n, reply) ->
                let
                    _ = call waits (\other -> other)
                    _ = send reply (n + 1)
                in loop ()
    in loop ()

-- answers after ten milliseconds
waits : Pid (Pid ())
waits = spawn \me ->
    let rec loop _ =
        let reply = receive me
        in
        let _ = spawn \own ->
            let _ = receiveTimeout own 10
            in send reply ()
        in loop ()
    in loop ()

ask n = call slow (\reply -> (n, reply))

answer = ask 41
_ = println "${answer}"
next = ask answer
_ = println "second ${next}"
_ = println "${map ask [next, next]}"

export
main _ =
    let _ = println "main ${next}"
    in 0
