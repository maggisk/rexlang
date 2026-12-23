-- A constant with a constraint has one value for each use, as at the top level.
-- expect:
--   once
--   1 2
--   again
--   again
--   1 b
--   after

import Std:IO (println)

export
main _ =
    let
        one : Int -> String
        one =
            let println "once"
            in show
        println "${one 1} ${one 2}"
        each : Show a => a -> String
        each =
            let println "again"
            in show
        println "${each 1} ${each "b"}"
        println "after"
    in 0
