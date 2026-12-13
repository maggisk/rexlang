-- rejects:
--   no Show instance for type Int -> Int, because functions cannot be shown
-- shows:
--   println next

import Std:IO (println)

next : Int -> Int
next n = n + 1

export
main _ =
    let _ = println next
    in 0
