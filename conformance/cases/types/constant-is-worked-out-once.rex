-- A constant that does something has one value, also if it is a function that needs
-- an impl. Its uses decide its type.
-- expect:
--   connecting to db
--   db: 1
--   db: 2
--   connecting to log
--   log: one
--   log: two

import Std:IO (println)

connect host =
    let _ = println "connecting to ${host}"
    in host

log conn x = println (conn ++ ": " ++ show x)

logger = log (connect "db")

tell conn x = println (conn ++ ": " ++ x)

export
main _ =
    let
        _ = logger 1
        _ = logger 2
        other = tell (connect "log")
        _ = other "one"
        _ = other "two"
    in 0
