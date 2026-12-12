-- Both pages define their own Msg and Model.
-- expect:
--   3 bx

import Std:IO (println)
import Pages.A as A
import Pages.B as B

export
main _ =
    let
        a = A.update (A.Click 2) A.init
        b = B.update (B.Type "x") B.init
        _ = println "${a.count} ${b.text}"
    in 0
