-- each does something before it is a function, so both = with each does too: once for each use
-- of both, and not again for each call of that.
-- expect:
--   each
--   12

import Std:IO (println)

each : Show a => a -> String
each =
    let _ = println "each"
    in show

with f x = f x

both : Show a => a -> String
both = with each

export
main _ =
    let g = both
    in
    let _ = println (g 1 ++ g 2)
    in 0
