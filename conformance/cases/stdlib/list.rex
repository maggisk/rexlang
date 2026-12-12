-- expect:
--   [2, 4] 10 [3, 2, 1]
--   [(1, a), (2, b)] Just 4

import Std:IO (println)
import Std:List (map, filter, foldl, reverse, zip, maximum, find)

export
main _ =
    let
        _ = println "${filter (\x -> x % 2 == 0) [1, 2, 3, 4]} ${foldl (\a b -> a + b) 0 [1, 2, 3, 4]} ${reverse [1, 2, 3]}"
        _ = println "${zip [1, 2] ["a", "b"]} ${find (\x -> x > 3) [1, 4, 5]}"
    in 0
