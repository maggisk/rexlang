-- f () = ... is a function and no constant, so its body runs for each call. A constant runs once, before main.
-- expect:
--   once
--   1
--   1
--   2
--   1
--   2
--   made
--   1

import Std:IO (println)
import Std:Process (Pid, spawn, send, receive, call)

cell () =
    let println "made"
    in spawn (loop 1)

loop n me =
    let send (receive me) n
    in loop (n + 1) me

quiet () = spawn (loop 1)

one =
    let println "once"
    in spawn (loop 1)

next pid = call pid (\me -> me)

export
main _ =
    let
        println (next (quiet ()))
        println (next (quiet ()))
        both = quiet ()
        _ = next both
        println (next both)
        println (next one)
        println (next one)
        println (next (cell ()))
    in 0
