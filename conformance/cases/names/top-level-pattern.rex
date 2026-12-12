-- expect:
--   3

import Std:IO (println)

let (a, b) = (1, 2)

export
main _ =
    let _ = println "${a + b}"
    in 0
