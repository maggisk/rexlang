-- expect:
--   1 2 3 4

import Std:IO (println)

let (a_b, c) = (1, 2)

let (a, b_c) = (3, 4)

export
main _ =
    let _ = println "${a_b} ${c} ${a} ${b_c}"
    in 0
