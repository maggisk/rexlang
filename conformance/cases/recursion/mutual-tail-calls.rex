-- expect:
--   true

import Std:IO (println)

isEven n =
    if n == 0 then
        true
    else
        isOdd (n - 1)

isOdd n =
    if n == 0 then
        false
    else
        isEven (n - 1)

export
main _ =
    let _ = println "${isEven 100000}"
    in 0
