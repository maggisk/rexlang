-- expect:
--   4

import Std:IO (println)
import Pages.A as A

step : A.Msg -> A.Model
step msg = A.update msg A.init

export
main _ =
    let
        model = step (A.Click 3)
        _ = println "${model.count}"
    in 0
