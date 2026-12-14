-- receive, call and the others work wherever an expression can stand: in helpers, arguments, conditions, matches,
-- literals, operators, local functions and functions that are passed on.
-- expect:
--   helper 1
--   argument 5
--   condition true
--   match 4
--   list [5, 6, 7]
--   tuple (8, 9)
--   record 10 Point { x = 11, y = 12 }
--   text 13 and 14
--   operators 31 false true
--   list in order [17, 18, 0]
--   map [19, 20]
--   foldl 63
--   filter [2]
--   pipe 24
--   partial 51
--   local 53
--   deep 30
--   nested 34
--   in a function 35
--   Ok 36 Err DivisionByZero
--   field 37
--   block 39

import Std:IO (println)
import Std:List (map, foldl, filter)
import Std:Process (Pid, spawn, send, receive, call)
import Std:Result (try)

type Point = { x : Int, y : Int }

type Source = { next : () -> Int, name : String }

-- never ends and never answers
idle : Pid ()
idle = spawn \me ->
    let rec loop _ =
        let _ = receive me
        in loop ()
    in loop ()

-- runs a function in an actor whose mailbox has the numbers from n on
from : Int -> (Pid Int -> b) -> b
from n f =
    call idle \reply ->
        let _ = spawn \me ->
            let
                _ = map (\i -> send me (n + i)) [0, 1, 2]
            in send reply (f me)
        in ()

next me = receive me

add a b = a + b

add3 a b c = a + b + c

twice f x = f (f x)

sumOf me n =
    if n == 0 then
        0
    else
        receive me + sumOf me (n - 1)

say : Show a => String -> a -> ()
say name value =
    let _ = println "${name} ${value}"
    in ()

export
main _ =
    let
        _ = say "helper" (from 1 next)
        _ = say "argument" (from 2 (\me -> add (receive me) (receive me)))
        _ = say "condition" (from 3 (\me -> if receive me == 3 then receive me == 4 else false))
        _ = say "match" (from 4 (\me -> match receive me
            when 4 -> 4
            when _ -> receive me))
        _ = say "list" (from 5 (\me -> [receive me, receive me, receive me]))
        _ = say "tuple" (from 8 (\me -> (receive me, receive me)))
        _ = say "record" (from 10 (\me ->
            let first = receive me
            in "${first} ${Point { x = receive me, y = receive me }}"))
        _ = println (from 13 (\me -> "text ${receive me} and ${receive me}"))
        _ = println (from 15 (\me ->
            let sum = receive me + receive me
            in "operators ${sum} ${receive me > 20 && receive me > 0} ${sum > 0 || receive me > 0}"))
        _ = say "list in order" (from 17 (\me -> receive me :: receive me :: [0]))
        _ = say "map" (from 19 (\me -> map (\_ -> receive me) [1, 2]))
        _ = say "foldl" (from 20 (\me -> foldl (\total _ -> total + receive me) 0 [1, 2, 3]))
        _ = say "filter" (from 22 (\me -> filter (\n -> receive me == 21 + n) [5, 2]))
        _ = say "pipe" (from 24 (\me -> receive me |> add 0))
        _ = say "partial" (from 25 (\me -> twice (add3 0 (receive me)) 1))
        _ = say "local" (from 26 (\me ->
            let both a =
                let b = receive me
                in a + b
            in both (receive me)))
        _ = say "deep" (from 9 (\me -> sumOf me 3))
        _ = say "nested" (from 33 (\me ->
            let _ = receive me
            in from (receive me) (\other -> receive other)))
        _ = say "in a function" (from 35 (\me -> (\wait -> wait ()) (\_ -> receive me)))
        _ = println (from 36 (\me -> "${try (\_ -> receive me)} ${try (\_ -> receive me / 0)}"))
        _ = say "field" (from 37 (\me ->
            let source = Source { next = \_ -> receive me, name = "mailbox" }
            in source.next ()))
        _ = say "block" (from 38 (\me ->
            let
                a = receive me
                b =
                    let c = receive me
                    in if c > a then c else a
            in b))
    in 0
