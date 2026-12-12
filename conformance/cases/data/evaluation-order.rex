-- && and || only look at their right side when it matters, and let bindings run
-- in order.
-- expect:
--   first
--   second
--   left
--   false true
--   left
--   right
--   true

import Std:IO (println)

say word result =
    let _ = println word
    in result

export
main _ =
    let
        _ = println "first"
        _ = println "second"
        a = say "left" false && say "never" true
        b = true || say "never" true
        _ = println "${a} ${b}"
        _ = println "${say "left" true && say "right" true}"
    in 0
