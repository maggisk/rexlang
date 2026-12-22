-- _ = e ignores what e gives, whatever type it has. It can stand between lines without it.
-- expect:
--   one
--   two
--   three
--   0

import Std:IO (println)
import Std:Maybe (Just)
import Std:Result (Result, Ok, Err)

fails : () -> Result Int String
fails _ = Err "ignored"

export
main _ =
    let
        _ = println "one"
        println "two"
        _ = fails ()
        _ = Just 1
        _ = println
        _ = println "three"
        x = 0
        _ = x
    in
    let _ = println x
    in x
