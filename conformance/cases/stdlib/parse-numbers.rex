-- The whole string has to be a number.
-- expect:
--   Just 42 Just -7 Nothing Nothing
--   Just 1.5 Nothing

import Std:IO (println)
import Std:String (parseInt, parseFloat)

export
main _ =
    let
        _ = println "${parseInt "42"} ${parseInt "-7"} ${parseInt "4x"} ${parseInt ""}"
        _ = println "${parseFloat "1.5"} ${parseFloat "1.5x"}"
    in 0
