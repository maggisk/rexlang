-- Sorting keeps the order of elements that are equal.
-- expect:
--   [1, 2, 3]
--   [a, b]
--   [3, 2, 1]
--   [(1, a), (1, b), (2, a)]
--   [Todo, Doing 1, Doing 2, Done]
--   [0.5, 1.0, NaN]
--   [(0, 0), (0, 3), (1, 1), (1, 4), (2, 2), (2, 5)]
--   60 1000 1000
--   true true true true
--   [3, 2, 1] [1, 2, 3]

import Std:IO (println)
import Std:List (all, filter, length, map, range, reverse, sort, sortBy, sortWith)

type Column = Todo | Doing Int | Done

-- numbers from 0 to 100 in no order, each with its place
numbers n =
    range 0 n |> map (\i -> (i * i * 31 % 101, i))

-- whether each pair comes before the next one
inOrder pairs =
    match pairs
        when [(a, i), (b, j)|rest] ->
            (a < b || a == b && i < j) && inOrder ((b, j) :: rest)
        when _ ->
            true

key pair =
    match pair
        when (a, _) ->
            a

sorts n =
    let sorted = sortBy key (numbers n)
    in length sorted == n && inOrder sorted

-- whether everything is still there if the function makes no sense
keepsAll order =
    range 0 40 |> all (\n -> sort (sortWith order (range 0 n)) == range 0 n)

export
main _ =
    let
        _ = println "${sort [3, 1, 2]}"
        _ = println "${sort ["b", "a"]}"
        _ = println "${sortBy (\x -> -x) [1, 3, 2]}"
        _ = println "${sort [(2, "a"), (1, "b"), (1, "a")]}"
        _ = println "${sort [Done, Doing 2, Todo, Doing 1]}"
        _ = println "${sort [0.0 / 0.0, 1.0, 0.5]}"
        _ = println "${range 0 6 |> map (\i -> (i % 3, i)) |> sortBy key}"
        sizes = range 0 60 |> filter sorts |> length
        large = if sorts 1000 then 1000 else 0
        backwards = if sort (reverse (range 0 1000)) == range 0 1000 then 1000 else 0
        _ = println "${sizes} ${large} ${backwards}"
        _ = println "${keepsAll (\_ _ -> LT)} ${keepsAll (\_ _ -> GT)} ${keepsAll (\a b -> compare (a * 7 % 5) (b * 3 % 4))} ${keepsAll (\a b -> if a % 3 == 0 then LT else compare b a)}"
        _ = println "${sortWith (\_ _ -> LT) [1, 2, 3]} ${sortWith (\_ _ -> GT) [1, 2, 3]}"
    in 0
