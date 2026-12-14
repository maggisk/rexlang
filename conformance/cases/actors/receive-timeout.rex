-- receiveTimeout waits for at most some milliseconds. With 0 or less it only looks.
-- expect:
--   Nothing Nothing Nothing
--   3000
--   Just 1 Just 2 Just 3 Nothing
--   Just 10
--   Just 11
--   Nothing
--   Just 20
--   Just 1 30

import Std:IO (println)
import Std:List (map, range, length)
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
        -- this would take long if each of them waited
        _ = println (inActor (\me -> "${length (map (\n -> receiveTimeout me (0 - n)) (range 0 3000))}"))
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
            let _ = later 20 me 11
            in "${receiveTimeout me 10000000000000}")
        _ = println (inActor \me ->
            let _ = later 5000 me 10
            in "${receiveTimeout me 10}")
        _ = println (inActor \me ->
            let _ = later 10 me 20
            in "${receiveTimeout me 5000}")
        -- the first message comes in time, and the time of the first wait means nothing for the second one
        _ = println (inActor \me ->
            let
                _ = later 1 me 1
                _ = later 400 me 30
                first = receiveTimeout me 300
            in "${first} ${receive me}")
    in 0
