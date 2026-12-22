-- The right side of <- can wait for the answer of an actor, also in a loop, a lambda and a function that gets functions.
-- expect:
--   asked
--   Ok 6
--   asked
--   Err no 0
--   Ok 20000
--   [Ok 11, Err no 0, Ok 13]
--   Just 5
--   Err ActorDied

import Std:IO (println)
import Std:List (map)
import Std:Maybe (Maybe, Just, Nothing)
import Std:Process (Pid, spawn, send, receive, call, tryCall)
import Std:Result (Result, Ok, Err)

type Question = Question Int (Pid (Result Int String))

server : Pid Question
server = spawn \me ->
    let rec loop _ =
        let
            (Question n from) = receive me
            send from (if n == 0 then Err "no 0" else Ok (n + 1))
        in loop ()
    in loop ()

ask n = call server (Question n)

asks a b =
    let
        println "asked"
        x <- ask a
        y <- ask b
    in Ok (x + y)

count n =
    if n == 20_000 then
        Ok n
    else
        let next <- ask n
        in count next

withAsk : (() -> Maybe Int) -> Maybe Int
withAsk f =
    let x <- f ()
    in Just (x + 1)

export
main _ =
    let
        println (asks 1 3)
        println (asks 0 3)
        println (count 1)
        println ([10, 0, 12] |> map (\n -> let x <- ask n in Ok x))
        println (withAsk (\_ ->
            match ask 3
                when Ok x ->
                    Just x
                when Err _ ->
                    Nothing))
        println (let _ <- tryCall (spawn \_ -> ()) (\reply -> reply) in Ok ())
    in 0
