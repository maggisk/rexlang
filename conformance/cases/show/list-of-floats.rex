-- expect:
--   [1.0, 2.5]
--   (1.0, [2.0])

import Std:IO (println)

export
main _ =
    let
        _ = println (show [1.0, 2.5])
        _ = println (show (1.0, [2.0]))
    in 0
