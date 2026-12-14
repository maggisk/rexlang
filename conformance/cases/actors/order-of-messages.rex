-- The messages of one sender arrive in the order in which it has sent them, also those of its calls.
-- expect:
--   [1, 2, 3, 4, 5, 6]
--   true true

import Std:IO (println)
import Std:List (map, range, filter, reverse)
import Std:Process (Pid, spawn, send, receive, call)

type Msg = Item Int Int | All (Pid [(Int, Int)])

collector _ = spawn \me ->
    let rec loop items =
        match receive me
            when Item from n ->
                loop ((from, n) :: items)
            when All reply ->
                let _ = send reply (reverse items)
                in loop items
    in loop []

-- what a sender has sent
of from items =
    items
        |> filter (\item -> match item when (f, _) -> f == from)
        |> map (\item -> match item when (_, n) -> n)

export
main _ =
    let
        one = collector ()
        _ = map (\n -> send one (Item 0 n)) [1, 2, 3]
        _ = call one All
        _ = map (\n -> send one (Item 0 n)) [4, 5, 6]
        _ = println "${of 0 (call one All)}"
        many = collector ()
        numbers = range 0 2000
        sender from = spawn \me ->
            let
                reply = receive me
                _ = map (\n -> send many (Item from n)) numbers
            in send reply ()
        senders = map sender [1, 2]
        -- both at the same time
        waiting = map (\s -> spawn \me ->
            let
                reply = receive me
                _ = call s (\mine -> mine)
            in send reply ()) senders
        _ = map (\w -> call w (\reply -> reply)) waiting
        items = call many All
        _ = println "${of 1 items == numbers} ${of 2 items == numbers}"
    in 0
