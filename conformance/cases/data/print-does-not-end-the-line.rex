-- expect:
--   abc

import Std:IO (print, println)

export
main _ =
    let
        _ = print "a"
        _ = print "b"
        _ = println "c"
    in 0
