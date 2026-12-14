-- A method can wait for a message too, also if a function only knows the trait. And so can what is made
-- again for each use.
-- expect:
--   Ann says hi to Bob
--   [3, 4]
--   silent
--   [silent, silent]
--   [silent, Ann says hi]
--   11

import Std:IO (println)
import Std:List (map)
import Std:Process (Pid, spawn, send, receive, call)

trait Source a where
    read : a -> String

type Silent = Silent

type Mailbox = Mailbox (Pid String)

type Pair a b = Pair a b

impl Source Silent where
    read _ = "silent"

impl Source Mailbox where
    read m =
        match m
            when Mailbox me ->
                receive me

impl Source (Pair a b) where
    read p =
        match p
            when Pair a b ->
                let first = read a
                in "${first} ${read b}"

readAll : Source a => [a] -> [String]
readAll sources = map read sources

-- never ends and never answers
idle : Pid ()
idle = spawn \me ->
    let rec loop _ =
        let _ = receive me
        in loop ()
    in loop ()

with : [m] -> (Pid m -> b) -> b
with messages f =
    call idle \reply ->
        let _ = spawn \me ->
            let _ = map (\m -> send me m) messages
            in send reply (f me)
        in ()

class : Num a => Pid a -> a
class me = receive me + fromInt2 me

fromInt2 : Num a => Pid a -> a
fromInt2 me = receive me

export
main _ =
    let
        _ = println (with ["Ann says", "hi to Bob"] (\me -> read (Pair (Mailbox me) (Mailbox me))))
        _ = println "${with ["3", "4"] (\me -> readAll [Mailbox me, Mailbox me])}"
        _ = println (read Silent)
        _ = println "${readAll [Silent, Silent]}"
        _ = println "${with ["Ann says hi"] (\me -> [read Silent, read (Mailbox me)])}"
        _ = println "${with [5, 6] class}"
    in 0
