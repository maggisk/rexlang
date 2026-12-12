-- A tail call costs no stack, however many there are.
-- expect:
--   20000000

import Std:IO (println)

count : Int -> Int -> Int
count n acc =
    if n == 0 then
        acc
    else
        count (n - 1) (acc + 1)

export
main _ =
    let _ = println "${count 20000000 0}"
    in 0
