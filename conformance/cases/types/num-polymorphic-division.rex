-- One function divides Ints and Floats, each by its own rules.
-- expect:
--   3 3.5

import Std:IO (println)

ratio a b = a / b

export
main _ =
    let _ = println "${ratio 7 2} ${ratio 7.0 2.0}"
    in 0
