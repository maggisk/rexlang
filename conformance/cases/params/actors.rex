-- Patterns as parameters of functions that wait for a message: the loop of an actor, functions that get functions, and lambdas.
-- expect:
--   (3, 60)
--   [2, 4, 6]
--   300000
--   (1, 2)
--   [Ok 11, Err 0]
--   12

import Std:IO (println)
import Std:List (map, foldl, range)
import Std:Process (Pid, spawn, send, receive, call)
import Std:Result (Result, Ok, Err)

type Msg = Add (Int, Int) | Get (Pid (Int, Int))

counter : () -> Pid Msg
counter () =
    spawn \me ->
        let rec loop (count, sum) =
            match receive me
                when Add (a, b) ->
                    loop (count + a, sum + b)
                when Get from ->
                    let send from (count, sum)
                    in loop (count, sum)
        in loop (0, 0)

doubler : Pid (Int, Pid Int)
doubler =
    spawn \me ->
        let rec loop () =
            let
                (n, from) = receive me
                send from (n * 2)
            in loop ()
        in loop ()

double (n, _) = call doubler (\from -> (n, from))

twice f (a, b) = (f (a, b), f (b, a))

check (n, m) =
    let x <- if double (n, m) == 0 then Err 0 else Ok (n + m)
    in Ok x

export
main _ =
    let
        c = counter ()
        send c (Add (1, 10))
        send c (Add (2, 50))
        println (call c Get)
        println ([(1, 0), (2, 0), (3, 0)] |> map (\(n, zero) -> double (n + zero, ())))
        println (foldl (\sum (a, b) -> sum + double (a, b)) 0 (range 1 100_001 |> map (\_ -> (1, "a"))) + 100_000)
        println (twice (\(a, _) -> double (a, 1) / 2) (1, 2))
        println (map check [(1, 10), (0, 1)])
        ask = \(a, b) c -> double (a, b) + double (c, b)
        println ([ask (1, 2)] |> foldl (\sum f -> sum + f 5) 0)
    in 0
