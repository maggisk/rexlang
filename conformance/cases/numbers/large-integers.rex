-- differs: an Int is exact up to 2^53 in JavaScript (docs/revival-plan.md, section 3)
-- expect native:
--   9007199254740993
--   9007199254740994
-- expect browser:
--   9007199254740992
--   9007199254740992

import Std:IO (println)

export
main _ =
    let
        x = 9007199254740993
        _ = println "${x}"
        _ = println "${x + 1}"
    in 0
