-- rejects:
--   PARSE ERROR
--   ')'

import Std:IO (println)

type Point = { x : Int }

export
main _ =
    let
        p = Point { x = 7 }
        _ = println "${p.x ) total junk}"
    in 0
