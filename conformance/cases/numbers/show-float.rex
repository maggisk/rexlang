-- A Float always shows a decimal point, so it cannot be taken for an Int.
-- expect:
--   2.0 4.5 0.1
--   2.0
--   [1.0, 2.5]
--   -3.0

import Std:IO (println)

export
main _ =
    let
        _ = println "${2.0} ${3.0 * 1.5} ${0.1}"
        _ = println (show 2.0)
        _ = println "${[1.0, 2.5]}"
        _ = println "${0.0 - 3.0}"
    in 0
