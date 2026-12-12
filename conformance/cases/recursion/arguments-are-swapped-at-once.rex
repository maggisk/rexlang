-- expect:
--   1 2
--   2 1

import Std:IO (println)

swap n a b =
    if n == 0 then
        "${a} ${b}"
    else
        swap (n - 1) b a

export
main _ =
    let
        _ = println (swap 2 1 2)
        _ = println (swap 3 1 2)
    in 0
