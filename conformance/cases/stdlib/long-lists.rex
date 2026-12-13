-- No function of Std:List uses stack for each element, and showing and comparing lists
-- does not either.
-- expect:
--   100000 100001 100000
--   100000 99999 99999 100000
--   50000 50000
--   100000 4999950000
--   200000 100000 100000
--   100000 (100000, 100000) 100000
--   199999 200000 50000 49999 50000
--   (50000, 50000) (50000, 50000)
--   true EQ LT
--   688890
--   Just 99999 Just 99999 Just 0 Just 99998

import Std:IO (println)
import Std:List as L
import Std:Maybe (Maybe, Just, Nothing, withDefault)
import Std:String as S

count xs = L.length xs

export
main _ =
    let
        xs = L.range 0 100000
        small x = x < 50000
        both pair = match pair when (a, b) -> (count a, count b)
        _ = println "${count xs} ${count (0 :: xs)} ${count (L.repeat 100000 1)}"
        _ = println "${count (L.map (\x -> x + 1) xs)} ${L.init xs |> withDefault [] |> count} ${L.tail xs |> withDefault [] |> count} ${count (L.indexedMap (\i x -> i + x) xs)}"
        _ = println "${count (L.filter small xs)} ${count (L.filterMap (\x -> if small x then Just x else Nothing) xs)}"
        _ = println "${count (L.reverse xs)} ${L.foldr (\x acc -> x + acc) 0 xs}"
        _ = println "${count (L.append xs xs)} ${count (L.concat (L.map (\x -> [x]) xs))} ${count (L.flatMap (\x -> [x]) xs)}"
        _ = println "${count (L.zip xs xs)} ${both (L.unzip (L.zip xs xs))} ${count (L.zipWith (\a b -> a + b) xs xs)}"
        _ = println "${count (L.intersperse 0 xs)} ${count (L.interleave xs xs)} ${count (L.take 50000 xs)} ${count (L.drop 50001 xs)} ${count (L.takeWhile small xs)}"
        _ = println "${both (L.span small xs)} ${both (L.partition small xs)}"
        _ = println "${eq xs (L.range 0 100000)} ${compare xs (L.range 0 100000) |> order} ${compare xs (L.append xs [1]) |> order}"
        _ = println (showInt (S.length (show xs)))
        _ = println (show (L.last xs) ++ " " ++ show (L.maximum xs) ++ " " ++ show (L.minimum xs) ++ " " ++ show (L.nth 99998 xs))
    in 0

order o =
    match o
        when LT ->
            "LT"
        when EQ ->
            "EQ"
        when GT ->
            "GT"
