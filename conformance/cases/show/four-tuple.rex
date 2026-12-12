-- expect:
--   (1, 2, 3, 4)

import Std:IO (println)

export
main _ =
    let _ = println "${(1, 2, 3, 4)}"
    in 0
