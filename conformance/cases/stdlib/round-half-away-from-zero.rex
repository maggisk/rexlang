-- round goes to the nearest Int, and away from zero if there are two. What is too large is the largest or smallest Int. In JavaScript that is
-- the number nearest to it, 2^63.
-- expect native:
--   3 -3 -4 1 -1
--   2 -2 0 0
--   4503599627370496 9007199254740992
--   0 0 0 0
--   9223372036854775807 -9223372036854775808 9223372036854775807 -9223372036854775808
--   9223372036854775807 -9223372036854775808
--   -3 -2 -2 2 3 2
-- expect browser:
--   3 -3 -4 1 -1
--   2 -2 0 0
--   4503599627370496 9007199254740992
--   0 0 0 0
--   9223372036854776000 -9223372036854776000 9223372036854776000 -9223372036854776000
--   9223372036854776000 -9223372036854776000
--   -3 -2 -2 2 3 2
-- differs: an Int is exact up to 2^53 in JavaScript (docs/revival-plan.md, section 6)

import Std:IO (println)
import Std:Math (round, floor, ceiling, truncate)

export
main _ =
    let
        nan = 0.0 / 0.0
        infinite = 1.0 / 0.0
        _ = println "${round 2.5} ${round (-2.5)} ${round (-3.5)} ${round 0.5} ${round (-0.5)}"
        _ = println "${round 2.4} ${round (-2.4)} ${round 0.49999999999999994} ${round (-0.49999999999999994)}"
        _ = println "${round 4503599627370495.5} ${round 9007199254740991.9}"
        _ = println "${round nan} ${floor nan} ${ceiling nan} ${truncate nan}"
        _ = println "${round infinite} ${floor (-infinite)} ${ceiling infinite} ${truncate (-infinite)}"
        _ = println "${truncate 10000000000000000000.0} ${round (-9223372036854775808.0)}"
        _ = println "${floor (-2.5)} ${ceiling (-2.5)} ${truncate (-2.5)} ${floor 2.5} ${ceiling 2.5} ${truncate 2.5}"
    in 0
