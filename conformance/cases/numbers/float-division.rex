-- expect:
--   3 3.5
--   3.5
--   [0.5, 1.5]

import Std:IO (println)
import Std:List (map)

type Size = { whole : Int, part : Float }

ratio a b = a * 1.0 / b

export
main _ =
    let
        size = Size { whole = 7, part = 7.0 }
        whole = size.whole / 2
        part = size.part / 2.0
        _ = println "${whole} ${part}"
        _ = println "${ratio 7.0 2.0}"
        _ = println "${map (\x -> x / 2.0) [1.0, 3.0]}"
    in 0
