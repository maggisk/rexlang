-- An exit code has 8 bits, so of a larger result of main the last 8 count. That is also so for one
-- that JavaScript cannot count with exactly.
-- expect:
--   9007199254740998
-- exit: 6

import Std:IO (println)

large : Int
large =
    9007199254740992 + 6

export
main _ =
    let _ = println "${large}"
    in large
