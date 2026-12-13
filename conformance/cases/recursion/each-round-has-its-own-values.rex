-- A function that is made in a round of a loop keeps the values of that round: what the
-- function got, what came out of a pattern, other local values, and impls.
-- expect:
--   [3 30 300, 2 20 200, 1 10 100]
--   [b1 a2 b3 a4]
--   [1, [1], [[1]]]
--   [in 1, in 2, in 3]
--   3 2 1

import Std:IO (println)
import Std:List (map, reverse)

inOneLoop n acc =
    match (n, n * 10)
        when (0, _) ->
            acc
        when (m, ten) ->
            let hundred = ten * 10
            in inOneLoop (n - 1) ((\_ -> "${n} ${ten} ${m * 100}") :: acc)

-- two functions, which use the same places for what they get
evens n acc = if n == 0 then acc else odds (n - 1) ((\_ -> "a${n}") :: acc) ""

odds n acc unused = if n == 0 then acc else evens (n - 1) ((\_ -> "b${n}") :: acc)

-- another impl in each round
deeper : Show a => Int -> a -> [() -> String] -> [() -> String]
deeper n x acc = if n == 0 then acc else deeper (n - 1) [x] ((\_ -> show x) :: acc)

-- a local function of each round
helpers n acc =
    let name text = text ++ " " ++ showInt n
    in if n == 0 then acc else helpers (n - 1) (name :: acc)

-- in a loop of a local function
countDown limit =
    let rec go n acc = if n > limit then acc else go (n + 1) ((\sep -> sep ++ showInt n) :: acc)
    in
    match go 1 []
        when [a, b, c] ->
            a "" ++ b " " ++ c " "
        when _ ->
            "other"

run fs = map (\f -> f ()) fs

joined texts =
    match texts
        when [] ->
            ""
        when [text] ->
            text
        when [text|rest] ->
            text ++ " " ++ joined rest

export
main _ =
    let
        _ = println (show (run (reverse (inOneLoop 3 []))))
        _ = println ("[" ++ joined (run (evens 4 [])) ++ "]")
        _ = println (show (run (reverse (deeper 3 1 []))))
        _ = println (show (map (\f -> f "in") (helpers 3 [])))
        _ = println (countDown 3)
    in 0
