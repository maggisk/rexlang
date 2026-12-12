-- Division drops the fraction and modulo takes the sign of its left side.
-- expect:
--   3 -3 1 -1
--   8 -8 3
--   255 1000000 14

import Std:IO (println)

negated a = -a

export
main _ =
    let
        a = 7
        b = 2
        _ = println "${a / b} ${(-7) / 2} ${7 % 3} ${(-7) % 3}"
        _ = println "${5 - -3} ${negated 8} ${a - b * 2}"
        _ = println "${0xFF} ${1_000_000} ${2 + 3 * 4}"
    in 0
