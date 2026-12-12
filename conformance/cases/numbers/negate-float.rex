-- expect:
--   -2.5
--   2.5

import Std:IO (println)

negated : Float -> Float
negated x = -x

export
main _ =
    let
        _ = println "${negated 2.5}"
        _ = println "${negated (negated 2.5)}"
    in 0
