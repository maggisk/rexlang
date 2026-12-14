-- What a stream has after the elements that somebody asks for is never worked out. It could take for ever.
-- expect:
--   one
--   two
--   [1, 2]
--   [1, 2] [1] []
--   [(1, a), (2, b)] [(a, 1), (b, 2)]
--   [11, 22]
--   [1, 2] 1 false
--   [1, 1, 2, 2]
--   [(0, 1), (1, 2)]

import Std:IO (println)
import Std:Maybe (withDefault)
import Std:Stream as S

-- has two elements, and looks for a third one for ever
two = S.from 1 |> S.filter (\x -> x < 3)

names = S.fromList ["a", "b"]

name x =
    if x == 1 then
        "one"
    else if x == 2 then
        "two"
    else
        "too much"

export
main _ =
    let
        _ = println (S.range 1 5 |> S.map (\x -> let _ = println (name x) in x) |> S.take 2)
        _ = println "${S.take 2 two} ${S.take 1 two} ${S.take 0 two}"
        -- the first stream ends, so the second one does not have to go on
        _ = println "${S.zip (S.fromList [1, 2]) (S.map name2 two) |> S.toList} ${S.zip names two |> S.toList}"
        _ = println (S.zipWith (\a b -> a + b) (S.fromList [10, 20]) two |> S.toList)
        _ = println "${S.takeWhile (\x -> x < 2) two |> more} ${withDefault 0 (S.head two)} ${S.isEmpty two}"
        _ = println (two |> S.flatMap (\x -> S.fromList [x, x]) |> S.take 4)
        _ = println (two |> S.indexedMap (\i x -> (i, x)) |> S.take 2)
    in 0

name2 x =
    if x == 1 then
        "a"
    else
        "b"

more xs =
    match xs
        when [x|_] ->
            [x, x + 1]
        when [] ->
            []
