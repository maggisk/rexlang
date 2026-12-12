-- expect:
--   20000000

import Std:IO (println)

count n acc =
    match n
        when 0 ->
            acc
        when _ ->
            let m = n - 1
            in count m (acc + 1)

export
main _ =
    let _ = println "${count 20000000 0}"
    in 0
