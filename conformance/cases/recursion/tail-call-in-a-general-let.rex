-- let r = f x in r ends with the call of f, also if the type of r is general.
-- expect:
--   1 [a]
--   [[]] [[1]] [[]]
--   [1] [b]

import Std:IO (println)
import Std:List (length)

fill : Int -> [a]
fill n =
    if n == 0 then
        []
    else
        let r = fill (n - 1)
        in r

-- the same with more steps before the call, some of which are general too
steps : Int -> [a] -> [[a]]
steps n xs =
    if n == 0 then
        [xs]
    else
        let all =
            let
                none = []
                f x = x
            in steps (f n - 1) (f none)
        in all

-- and in a local function
both n =
    let rec go i =
        if i == 0 then
            ([], [])
        else
            let pair = go (i - 1)
            in pair
    in go n

export
main _ =
    let
        _ = println "${length (1 :: fill 1000000)} ${"a" :: fill 3}"
        _ = println "${steps 1000000 [1]} ${steps 0 [1]} ${steps 1 ["a"]}"
        (a, b) = both 1000000
        _ = println "${1 :: a} ${"b" :: b}"
    in 0
