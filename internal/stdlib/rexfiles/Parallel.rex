-- | How many processors there are to run actors at the same time. In JavaScript that is 1, because it does one thing at a time.
export external numCPU : Int

test "numCPU is positive" =
    assert (numCPU > 0)

import Std:List (map, length, take, drop, concat, reverse)
import Std:Process (spawn, send, receive, call)


-- | Apply a function to each element in parallel (one process per element).
-- Results are returned in the same order as the input list.
export
pmap : (a -> b) -> [a] -> [b]
pmap f lst =
    let pids = map (\x ->
        spawn \me ->
            let result = f x
            in let caller = receive me
            in send caller result
    ) lst
    in
    pids |> map (\pid -> call pid (\replyPid -> replyPid))

test "pmap preserves order" =
    let result = pmap (\x -> x * 2) [1, 2, 3, 4, 5]
    assert (result == [2, 4, 6, 8, 10])

test "pmap on empty list" =
    let result = pmap (\x -> x + 1) []
    assert (result == [])


-- | Apply a function to each element in parallel, using at most n workers.
-- The list is split into n chunks; each chunk is processed by one worker. There is always at least one, also if n is not positive.
export
pmapN : Int -> (a -> b) -> [a] -> [b]
pmapN n f lst =
    let
        total = length lst
        workers = if n < 1 then 1 else if n > total then total else n
        size = if total == 0 then
                    1
                else
                    (total + workers - 1) / workers
    in
    let rec chunks found l =
        match l
            when [] ->
                reverse found
            when _ ->
                chunks (take size l :: found) (drop size l)
    in
    let pids = map (\chunk ->
        spawn \me ->
            let result = map f chunk
            in let caller = receive me
            in send caller result
    ) (chunks [] lst)
    in
    pids |> map (\pid -> call pid (\replyPid -> replyPid)) |> concat

test "pmapN preserves order" =
    let result = pmapN 2 (\x -> x * 10) [1, 2, 3, 4, 5]
    assert (result == [10, 20, 30, 40, 50])

test "pmapN on empty list" =
    let result = pmapN 4 (\x -> x + 1) []
    assert (result == [])

test "pmapN without workers" =
    assert (pmapN 0 (\x -> x + 1) [1, 2, 3] == [2, 3, 4])
    assert (pmapN (-5) (\x -> x + 1) [1, 2, 3] == [2, 3, 4])

test "pmapN with 1 worker" =
    let result = pmapN 1 (\x -> x * x) [1, 2, 3]
    assert (result == [1, 4, 9])
