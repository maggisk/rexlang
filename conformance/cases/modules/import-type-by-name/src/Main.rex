-- expect:
--   4

import Std:IO (println)
import Pages.A (Msg, Model, Click, update, init)

step : Msg -> Model
step msg = update msg init

export
main _ =
    let
        model = step (Click 3)
        _ = println "${model.count}"
    in 0
