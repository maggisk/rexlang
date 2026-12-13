-- Nothing says what would be in these lists. No impl is needed for that, because there is
-- nothing that it could be called for. Mentioning the method is fine too.
-- expect:
--   [] []
--   [] Nothing [[], []]
--   true EQ
--   0
--   [] 0

import Std:IO (println)
import Std:List as L
import Std:Maybe (Maybe, Just, Nothing)

trait Weight a where
    weight : a -> Int -> Int

impl Weight Int where
    weight a n = a * n

total xs = L.foldl (\acc x -> acc + weight x 1) 0 xs

list m =
    match m
        when Just x ->
            [show x]
        when Nothing ->
            []

keep f xs = if L.isEmpty xs then 0 else 1

export
main _ =
    let
        _ = println (show (L.map show []) ++ " " ++ show [])
        _ = println (show (L.map (\x -> show [x]) []) ++ " " ++ show Nothing ++ " " ++ show [[], []])
        _ = println (show (eq [] []) ++ " " ++ (if compare [] [] == EQ then "EQ" else "other"))
        _ = println (show (total []))
        _ = println (show (L.maximum [] |> list) ++ " " ++ show (keep weight []))
    in 0
