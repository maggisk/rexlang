-- double is inferred as Num a => a -> a.
-- expect:
--   3.5 8
--   6.25 9

import Std:IO (println)

double x = x + x

square : Num a => a -> a
square x = x * x

export
main _ =
    let
        _ = println "${double 1.75} ${double 4}"
        _ = println "${square 2.5} ${square 3}"
    in 0
