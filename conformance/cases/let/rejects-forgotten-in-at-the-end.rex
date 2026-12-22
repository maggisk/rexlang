-- A let without in, and then another definition.
-- rejects:
--   this let has no 'in': write 'in' below its lines, and then what the let gives
-- shows:
--       let

import Std:IO (println)

export
main _ =
    let
        println "a"
        0

other = 1
