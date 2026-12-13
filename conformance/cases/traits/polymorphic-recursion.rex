-- nest calls itself with a list of what it got, so every call has another type. There is no
-- limit to them, so each call gets its impl from the one before.
-- expect:
--   [[[1]]]
--   402
--   ((1, 1), (1, 1))
--   3 true

import Std:IO (println)
import Std:String as S

nest : Show a => Int -> a -> String
nest n x =
    if n == 0 then
        show x
    else
        nest (n - 1) [x]

-- the same, but not at the end of the function
depth : Show a => Int -> a -> Int
depth n x =
    if n == 0 then
        S.length (show x)
    else
        depth (n - 1) [x] + 0

pairs : Show a => Int -> a -> String
pairs n x =
    if n == 0 then
        show x
    else
        pairs (n - 1) (x, x)

-- through another function, and with more than one trait
grow : (Ord a, Show a) => Int -> a -> a -> (Int, Bool)
grow n x y =
    if n == 0 then
        (S.length (show x), compare x y == LT)
    else
        growMore (n - 1) [x] [y]

growMore : (Show a, Ord a) => Int -> a -> a -> (Int, Bool)
growMore n x y = grow n x y

export
main _ =
    let
        _ = println (nest 3 1)
        _ = println (showInt (depth 200 11))
        _ = println (pairs 2 1)
        (size, less) = grow 1 1 2
        _ = println "${size} ${less}"
    in 0
