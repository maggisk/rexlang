-- Dividing a Float by zero is not an error.
-- expect:
--   Infinity -Infinity NaN

import Std:IO (println)

export
main _ =
    let
        zero = 0.0
        one = 1.0
        _ = println "${one / zero} ${(0.0 - one) / zero} ${zero / zero}"
    in 0
