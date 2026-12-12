-- main is inferred as Show a => a -> Int, which covers [String].
-- expect:
--   started

import Std:IO (println)

unused _ = "started"

export
main args =
    let _ = println (unused (\_ -> show args))
    in 0
