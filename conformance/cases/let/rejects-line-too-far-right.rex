-- A line that is indented further belongs to the one above.
-- rejects:
--   this line is further to the right than the start of the line above it, so it belongs to that one. All lines of a let start in the same column
-- shows:
--   b = 2

import Std:IO (println)

export
main _ =
    let
        println "a"
          b = 2
    in b
