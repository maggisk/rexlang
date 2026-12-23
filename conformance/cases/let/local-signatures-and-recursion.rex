-- expect:
--   even odd
--   [[[a]]] 1
--   3 2
--   <0> 0 <x> x
--   500000500000
--   (3, 3) ([], [])

import Std:IO (println)

parity n =
    let rec
        even : Int -> String
        even n = if n == 0 then "even" else odd (n - 1)
    and
        odd : Int -> String
        odd n = if n == 0 then "odd" else even (n - 1)
    in even n

-- Each call is for another type than the one before it. That takes a signature
nested _ =
    let rec
        nest : Show a => Int -> a -> String
        nest n x = if n == 0 then show x else nest (n - 1) [x]
    in "${nest 3 "a"} ${nest 0 1}"

sizes xs ys =
    let
        rec
            size : [a] -> Int
            size zs =
                match zs
                    when [] ->
                        0
                    when [_|rest] ->
                        1 + size rest
    in "${size xs} ${size ys}"

-- Only one of the two has a signature, and the other one uses it with two types
mixed _ =
    let rec
        first : Show a => Int -> a -> String
        first n x = if n == 0 then show x else second (n - 1) x
    and second n x = if n == 0 then "<${x}>" else first (n - 1) x
    in "${first 1 0} ${second 1 0} ${first 1 "x"} ${second 1 "x"}"

-- A loop
sum n =
    let rec
        go : Int -> Int -> Int
        go acc i = if i > n then acc else go (acc + i) (i + 1)
    in go 0 1

loopFor : Show a => a -> (a, String)
loopFor x =
    let rec
        go : Show b => Int -> b -> (a, b) -> (a, String)
        go n y last =
            if n == 0 then
                match last
                    when (z, _) ->
                        (z, show y)
            else
                go (n - 1) y (x, y)
    in go 3 x (x, x)

export
main _ =
    let
        println "${parity 10} ${parity 7}"
        println (nested ())
        println (sizes [1, 2, 3] ["a", "b"])
        println (mixed ())
        println "${sum 1000000}"
        nothing : [Int]
        nothing = []
        println "${loopFor 3} ${loopFor nothing}"
    in 0
