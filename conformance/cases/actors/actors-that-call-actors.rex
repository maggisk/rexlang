-- expect:
--   42
--   [2, 4, 6]

import Std:IO (println)
import Std:List (map)
import Std:Parallel (pmap)
import Std:Process (Pid, spawn, send, receive, call)

type Job = Job Int (Pid Int)

doubler me =
    let rec loop _ =
            match receive me
                when Job n reply ->
                    let _ = send reply (n * 2)
                    in loop ()
    in loop ()

export
main _ =
    let
        worker = spawn doubler
        front = spawn \me ->
            match receive me
                when Job n reply ->
                    send reply (call worker (\r -> Job (n + 1) r))
        _ = println "${call front (\r -> Job 20 r)}"
        _ = println "${pmap (\x -> x * 2) [1, 2, 3]}"
    in 0
