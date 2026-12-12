-- expect:
--   10000000.0
--   1234567.5
--   0.0001

import Std:IO (println)

export
main _ =
    let
        _ = println "${10000000.0}"
        _ = println "${1234567.5}"
        _ = println "${0.0001}"
    in 0
