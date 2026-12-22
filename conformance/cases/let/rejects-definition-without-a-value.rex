-- A definition that somebody still has to write.
-- rejects:
--   'b' has no value here: write it after '=', on the same line or further to the right than the start of this one
-- shows:
--   b =

import Std:IO (println)

export
main _ =
    let
        println "a"
        b =
        println "c"
    in 0
