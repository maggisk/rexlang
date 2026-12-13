-- A function and the functions inside of it can call each other at their end for ever. The
-- same goes for an actor that handles messages that way.
-- expect:
--   1000000
--   500000 500000
--   666666 done
--   [1 b, 1 a, 2 b, 2 a]
--   a b
--   333333
--   200000

import Std:IO (println)
import Std:List (map)
import Std:Process (Pid, spawn, send, receive, call)

-- one path through the local function
steps n acc =
    let next k = steps (n - 1) (acc + k)
    in if n == 0 then acc else next 1

-- several, some of which go through another one first
split n evens odds =
    let
        even k = split (n - 1) (evens + k) odds
        odd k = split (n - 1) evens (odds + k)
        choose k = if n % 2 == 0 then even k else odd k
    in if n == 0 then (evens, odds) else choose 1

-- an inner loop that starts the outer one again, or ends it
search limit from text =
    let rec inner i =
            if i > limit then
                showInt from ++ " done"
            else if i % 3 == 0 && i > from then
                search limit i text
            else
                inner (i + 1)
    in inner from

-- functions that are made on the way keep the values of their round
makers n acc =
    let rec inner names made =
            match names
                when [] ->
                    makers (n - 1) made
                when [name|rest] ->
                    inner rest ((\_ -> "${n} ${name}") :: made)
    in if n == 0 then acc else inner ["a", "b"] acc

-- a local function that is also used as a value is a function like others
both x =
    let name _ = x
    in if x == "" then name () else describe name

describe f = f () ++ " b"

-- the outer loop is not left by the inner one, which only works out a value
count n acc =
    let
        rec_ = 3
        rounded =
            let rec down k = if k % rec_ == 0 then k / rec_ else down (k - 1)
            in down n
    in if acc > 0 then acc else count (n - 1) rounded

type Msg = Add Int | Get (Pid Int)

counter = spawn \me ->
    let rec loop total =
            let handle msg =
                    match msg
                        when Add n ->
                            loop (total + n)
                        when Get reply ->
                            let _ = send reply total
                            in loop total
            in
            let msg = receive me
            in handle msg
    in loop 0

sendAll n = if n == 0 then () else let _ = send counter (Add 2) in sendAll (n - 1)

pair p =
    let (a, b) = p
    in "${a} ${b}"

export
main _ =
    let
        _ = println "${steps 1000000 0}"
        _ = println (pair (split 1000000 0 0))
        _ = println (search 666668 0 "")
        _ = println (show (makers 2 [] |> map (\f -> f ())))
        _ = println (both "a")
        _ = println "${count 1000001 0}"
        _ = sendAll 1000
        _ = sendInParts 99
        _ = println "${call counter Get}"
    in 0

-- waits for an answer now and then, so that the mailbox does not get full
sendInParts n =
    if n == 0 then
        ()
    else
        let
            _ = call counter Get
            _ = sendAll 1000
        in sendInParts (n - 1)
