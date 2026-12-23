-- Main module: demonstrates user module imports

import Lib.Helpers as H
import Std:IO (println)
import Utils (double, greet)

main _ =
    let
        println (greet "World")
        println "double 21 = ${double 21}"
        println "sumDoubles [1,2,3] = ${H.sumDoubles [1, 2, 3]}"
        println "squares [1,2,3] = ${H.squares [1, 2, 3]}"
    in 0
