-- The same happens if a function does not know that its numbers are Ints. Floats have infinity.
-- expect:
--   Infinity
-- fails:
--   error: division by zero (line 10)

import Std:IO (println)

divide : Num a => a -> a -> a
divide a b = a / b

export
main _ =
    let
        _ = println "${divide 1.0 0.0}"
        _ = println "${divide 1 0}"
    in 0
