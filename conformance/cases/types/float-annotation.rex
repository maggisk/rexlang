-- Operands take their type from the signature.
-- expect:
--   3.5
--   1.5

import Std:IO (println)

add : Float -> Float -> Float
add a b = a + b

average : Float -> Float -> Float
average a b = (a + b) / 2.0

export
main _ =
    let
        _ = println "${add 1.5 2.0}"
        _ = println "${average 1.0 2.0}"
    in 0
