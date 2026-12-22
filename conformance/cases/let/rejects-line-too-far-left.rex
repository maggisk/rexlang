-- A line that is indented less than the others.
-- rejects:
--   there should be an 'in' before this, or it is a line of the let above and has to start in the same column as the others
-- shows:
--   println "b"

import Std:IO (println)

export
main _ =
    let
        println "a"
      println "b"
    in 0
