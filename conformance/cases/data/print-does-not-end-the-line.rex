-- print does not end the line. Like println, it calls show once.
-- expect:
--   abc
--   show is called
--   loud, 1 2

import Std:IO (print, println)

type Loud = Loud

impl Show Loud where
    show _ =
        let _ = println "show is called"
        in "loud"

export
main _ =
    let
        _ = print "a"
        _ = print "b"
        _ = println "c"
        _ = print Loud
        _ = print ", "
        _ = print 1
        _ = println " 2"
    in 0
