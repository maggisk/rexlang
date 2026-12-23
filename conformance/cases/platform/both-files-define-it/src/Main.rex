-- What Host.rex declares is defined by the file for the target. It is used here by name and
-- through the name of the module, and by Host.rex itself.
-- expect:
--   small
--   small: 3
--   3 items, [1, 2, 3]
--   Point { x = 1, y = 2 }
--   10 true
--   6

import Std:IO (println)
import Host (label, describe, summary)
import Host as H

export
main _ =
    let
        println label
        println (describe 3)
        println (summary [1, 2, 3])
        println "${H.move (H.Point { x = 0, y = 1 })}"
        println "${H.countDown 10} ${H.isEven 10}"
        println "${H.fold (\n sum -> n + sum) 0 [1, 2, 3]}"
    in 0
