-- receiveTimeout waits for at most some milliseconds. With 0 or less it only looks.
-- expect:
--   Nothing Nothing Nothing
--   Just 1 Just 2 Just 3 Nothing
--   Just 10
--   Nothing
--   Just 20

import Std:IO (println)
import Std:Process (Pid, spawn, receive, receiveTimeout, send, call)

-- never ends and never answers
idle : Pid ()
idle = spawn \me ->
    let rec loop _ =
        let _ = receive me
        in loop ()
    in loop ()

-- runs a function in an actor of its own, and returns what it returns
inActor : (Pid a -> b) -> b
inActor f =
    call idle \reply ->
        let _ = spawn \me -> send reply (f me)
        in ()

later ms to msg = spawn \me ->
    let _ = receiveTimeout me ms
    in send to msg

export
main _ =
    let
        _ = println (inActor (\me -> "${receiveTimeout me 0} ${receiveTimeout me (0 - 5)} ${receiveTimeout me 5}"))
        _ = println (inActor \me ->
            let
                _ = send me 1
                _ = send me 2
                _ = send me 3
            in "${receiveTimeout me 0} ${receiveTimeout me (0 - 1)} ${receiveTimeout me 1000} ${receiveTimeout me 1}")
        _ = println (inActor \me ->
            let _ = later 20 me 10
            in "${receiveTimeout me 100000000000000}")
        _ = println (inActor \me ->
            let _ = later 5000 me 10
            in "${receiveTimeout me 10}")
        _ = println (inActor \me ->
            let _ = later 10 me 20
            in "${receiveTimeout me 5000}")
    in 0
