-- Division of Ints leaves out what comes after the point, and the rest has the sign of the left side.
-- expect:
--   3 -3 -3 3
--   1 -1 1 -1
--   3 -3 -3 3
--   0 1 -1

import Std:IO (println)

divide : Num a => a -> a -> a
divide a b = a / b

export
main _ =
    let
        _ = println "${7 / 2} ${(0 - 7) / 2} ${7 / (0 - 2)} ${(0 - 7) / (0 - 2)}"
        _ = println "${7 % 2} ${(0 - 7) % 2} ${7 % (0 - 2)} ${(0 - 7) % (0 - 2)}"
        _ = println "${divide 7 2} ${divide (0 - 7) 2} ${divide 7 (0 - 2)} ${divide (0 - 7) (0 - 2)}"
        _ = println "${0 / 5} ${5 / 5} ${(0 - 5) / 5}"
    in 0
