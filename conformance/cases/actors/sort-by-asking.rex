-- The function that List.sortWith gets can do what the code around it can: ask an actor, and receive in the actor itself.
-- expect:
--   [5, 4, 3, 2, 1]
--   [1, 2, 3]
--   [c, b, a]

import Std:IO (println)
import Std:List (sortWith, sortBy)
import Std:Process (Pid, spawn, send, receive, call)

type Ask = Ask Int Int (Pid Ordering)

type Msg = Number Int | Reply (Pid [Int])

judge =
    spawn \me ->
        let rec loop _ =
            match receive me
                when Ask a b reply ->
                    let _ = send reply (compare b a)
                    in loop ()
        in loop ()

-- what it got last from itself
number : Pid Msg -> Int -> Int
number me n =
    let _ = send me (Number n)
    in
    match receive me
        when Number m ->
            m
        when Reply _ ->
            0

sorter =
    spawn \me ->
        match receive me
            when Reply to ->
                send to (sortWith (\a b -> compare (number me a) (number me b)) [2, 3, 1])
            when Number _ ->
                ()

weigh : String -> Int
weigh name =
    call (spawn \me -> send (receive me) (if name == "a" then 3 else if name == "b" then 2 else 1)) (\reply -> reply)

export
main _ =
    let
        _ = println (sortWith (\a b -> call judge (Ask a b)) [3, 1, 4, 5, 2])
        _ = println (call sorter Reply)
        _ = println (sortBy weigh ["a", "b", "c"])
    in 0
