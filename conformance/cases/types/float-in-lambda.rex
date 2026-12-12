-- Operands take their type from how the lambda is used.
-- expect:
--   3.75

import Std:IO (println)
import Std:List (foldl)

total : [Float] -> Float
total xs = foldl (\a b -> a + b) 0.0 xs

export
main _ =
    let _ = println "${total [1.5, 2.25]}"
    in 0
