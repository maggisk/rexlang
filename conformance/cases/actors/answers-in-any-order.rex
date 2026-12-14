-- An actor answers two of three calls, in any order, and ends. Whoever still waits then hears of it.
-- expect:
--   [2, 2, 2, 2, 2, 2]
--   [1, 1, 1, 1, 1, 1]

import Std:IO (println)
import Std:List (map, filter, length)
import Std:Parallel (pmap)
import Std:Process (Pid, CallError, spawn, send, receive, tryCall)
import Std:Result (Result, Ok, Err)

type Msg = Ask (Pid Int) | IsOver

-- the replies in the order in which the calls came
collect : Pid Msg -> Int -> [Pid Int]
collect me n =
    if n == 0 then
        []
    else
        match receive me
            when Ask reply ->
                reply :: collect me (n - 1)
            when IsOver ->
                collect me n

-- answers one of them, and waits until that call is over
answer : Pid Msg -> [Pid Int] -> Int -> ()
answer me replies n =
    match replies
        when [] ->
            ()
        when [reply | rest] ->
            if n == 0 then
                let
                    _ = send reply 1
                    _ = receive me
                in ()
            else
                answer me rest (n - 1)

results : Int -> Int -> [Result Int CallError]
results first second =
    let
        target = spawn \me ->
            let
                replies = collect me 3
                _ = answer me replies first
            in answer me replies second
        ask _ =
            let
                result = tryCall target Ask
                _ = send target IsOver
            in result
    in pmap ask [1, 2, 3]

isAnswer result =
    match result
        when Ok _ ->
            true
        when Err _ ->
            false

export
main _ =
    let
        all = [results 0 1, results 0 2, results 1 0, results 1 2, results 2 0, results 2 1]
        _ = println "${map (\list -> length (filter isAnswer list)) all}"
        _ = println "${map (\list -> length (filter (\r -> not (isAnswer r)) list)) all}"
    in 0
