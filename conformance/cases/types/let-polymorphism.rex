-- expect:
--   1 a

import Std:IO (println)

export
main _ =
    let
        same = \x -> x
        _ = println "${same 1} ${same "a"}"
    in 0
