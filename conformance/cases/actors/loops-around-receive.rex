-- An actor can have loops of its own between two messages, wait in some rounds of a loop and
-- not in others, and go on from inside of a local function.
-- expect:
--   1000000
--   3 [c, b, a]
--   7

import Std:IO (println)
import Std:Process (Pid, spawn, send, receive, call)

type Msg = Work Int (Pid Int) | Stop

-- counts far between two messages
worker = spawn \me ->
    let rec loop total =
            match receive me
                when Work n reply ->
                    let rec count i = if i >= n then i else count (i + 1)
                    in
                    let
                        done = count 0
                        _ = send reply (total + done)
                    in loop (total + done)
                when Stop ->
                    ()
    in loop 0

type Item = Item String | Show (Pid String)

-- waits for three items, skipping rounds in between
collector = spawn \me ->
    let rec
        collect rounds items =
            if rounds % 2 == 1 then
                collect (rounds + 1) items
            else if rounds >= 6 then
                finish items
            else
                next rounds items
        and next rounds items =
            let msg = receive me
            in
            match msg
                when Item text ->
                    collect (rounds + 1) (text :: items)
                when Show reply ->
                    let _ = send reply "too early"
                    in finish items
        and finish items =
            let msg = receive me
            in
            match msg
                when Show reply ->
                    let _ = send reply (showInt (length items) ++ " " ++ show items)
                    in finish items
                when Item _ ->
                    finish items
    in collect 0 []

length xs =
    match xs
        when [] ->
            0
        when [_|rest] ->
            1 + length rest

export
main _ =
    let
        _ = println "${call worker (Work 1000000)}"
        _ = send collector (Item "a")
        _ = send collector (Item "b")
        _ = send collector (Item "c")
        _ = println (call collector Show)
        _ = println "${call worker (Work 7) - 1000000}"
        _ = send worker Stop
    in 0
