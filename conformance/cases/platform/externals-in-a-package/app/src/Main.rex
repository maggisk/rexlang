-- A package and the program itself declare functions of the host. Each target has an external and a
-- companion file for them, or Rex code.
-- expect:
--   HI
--   4 [1, 2, 3]
--   Ok 5
--   Err nothing
--   7

import Std:IO (println)
import lib:Host (shout)
import lib:Host as Lib
import Own (twice, version)
import Own as Own

export
main _ =
    let
        println (shout "hi")
        println "${Lib.count "abcd"} ${Own.collect (\add -> add 3 (add 2 (add 1 [])))}"
        println "${Own.check 5}"
        println "${Own.check 0}"
        println "${twice 3 + version}"
    in 0
