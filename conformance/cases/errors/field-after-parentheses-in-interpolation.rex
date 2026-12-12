-- (p).x is no expression, so it is an error inside "${...}" just like outside.
-- rejects:
--   Parse error
--   '.'

import Std:IO (println)

type Point = { x : Int }

export
main _ =
    let
        p = Point { x = 7 }
        _ = println "${(p).x}"
    in 0
