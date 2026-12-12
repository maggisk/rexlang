-- expect:
--   4 1

import Std:IO (println)
import Pages.A as A

export
main _ =
    let
        clicked = A.update (A.Click 3) A.init
        other = A.update A.Other A.init
        _ = println "${clicked.count} ${other.count}"
    in 0
