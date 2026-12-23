-- expect:
--   3 2

-- The signature of one definition says nothing about where the lines of the next one can start

import Std:IO (println)
import Std:Math (max)

f x =
    let rec a y = c y 1
    and
        b : Int -> Int
        b y = y
    and c y z = max
        (b y)
        z
    in a x

g x =
    let rec a y = c y
    and
        b : Int -> Int
        b y = y
    and c y = b y
        -1
    in a x

export
main _ =
    let println "${f 3} ${g 3}"
    in 0
