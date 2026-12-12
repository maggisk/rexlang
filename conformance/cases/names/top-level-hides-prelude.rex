-- expect:
--   mine 3

import Std:IO (println)

show _ = "mine"

error = 3

export
main _ =
    let _ = println (show 1 ++ " ${error}")
    in 0
