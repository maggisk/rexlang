-- A Float shows the same on both targets, whatever its size, and wherever it is.
-- expect:
--   0.0 -0.0 1.0 -2.5
--   123456789012345680000.0 1e+21 -1.901475900342344e+30
--   0.000001 1e-7 1.25e-10
--   0.1 0.30000000000000004 1234567.891 100.0
--   Infinity -Infinity NaN
--   [1.0, 2.0] (3.0, [], ()) Just 4.0
--   [1.0, 2.0] (3.0, [], ()) [(1, 2.0)]
--   -0.0 -0.0 -Infinity Infinity -Infinity NaN

import Std:IO (println)
import Std:Maybe (Just)
import Std:Math (pow)

export
main _ =
    let
        zero = 0.0
        _ = println "${zero} ${-zero} ${1.0} ${-2.5}"
        _ = println (show 123456789012345680000.0 ++ " " ++ show (pow 10.0 21.0) ++ " " ++ show (-1.5 * pow 2.0 100.0))
        _ = println (show 0.000001 ++ " " ++ show 0.0000001 ++ " " ++ show 0.000000000125)
        _ = println "${0.1} ${0.1 + 0.2} ${1234567.891} ${100.0}"
        _ = println "${1.0 / zero} ${-1.0 / zero} ${zero / zero}"
        _ = println (show [1.0, 2.0] ++ " " ++ show (3.0, [], ()) ++ " " ++ show (Just 4.0))
        _ = println "${[1.0, 2.0]} ${(3.0, [], ())} ${[(1, 2.0)]}"
        -- the same with literals
        _ = println "${-0.0} ${0.0 * -1.0} ${1.0 / -0.0} ${1.0 / 0.0} ${-1.0 / 0.0} ${0.0 / 0.0}"
    in 0
