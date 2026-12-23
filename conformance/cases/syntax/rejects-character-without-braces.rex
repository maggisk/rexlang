-- The way of writing it that many other languages have.
-- rejects:
--   \u needs braces around the number: \u{00e9} at line 12, col 21
-- shows:
--   "caf\u00e9"

import Std:IO (println)

export
main _ =
    let
        println "caf\u00e9"
    in 0
