-- expect:
--   20000000

import Std:IO (println)

count total =
    let rec loop n acc =
            if n == 0 then
                acc
            else
                loop (n - 1) (acc + 1)
    in loop total 0

export
main _ =
    let _ = println "${count 20000000}"
    in 0
