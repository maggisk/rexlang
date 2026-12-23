-- A function that takes its arguments apart and ends in a call of itself, or of another one that calls it, uses no stack.
-- expect:
--   500000500000
--   (1000000, 3)
--   true
--   500000500000
--   1000000
--   1000000

import Std:IO (println)

type State = { n : Int, sum : Int }

sumTo (n, sum) =
    if n == 0 then
        sum
    else
        sumTo (n - 1, sum + n)

swapping (a, b) n (c, _) =
    if n == 0 then
        (a, c)
    else
        swapping (a + 1, b) (n - 1) (b, c)

run (State { n = n, sum = sum }) =
    match n
        when 0 ->
            sum
        when _ ->
            run (State { sum = sum + n, n = n - 1 })

count () n =
    if n == 1_000_000 then
        n
    else
        count () (n + 1)

export
main _ =
    let
        println (sumTo (1_000_000, 0))
        println (swapping (0, 3) 1_000_000 (3, 0))
    in
    let rec even (n, _) =
            n == 0 || odd (n - 1, "a")
        and odd (n, text) =
            n != 0 && even (n - 1, text)
    in
    let
        println (even (1_000_000, ""))
        println (run (State { n = 1_000_000, sum = 0 }))
        println (count () 0)
    in
    let rec go = \(n, end) -> if n == end then n else go (n + 1, end)
    in
    let println (go (0, 1_000_000))
    in 0
