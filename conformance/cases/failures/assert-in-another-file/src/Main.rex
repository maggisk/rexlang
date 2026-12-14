-- expect:
--   1
-- fails:
--   assert failed at line 5 of src/Checks.rex

import Std:IO (println)
import Checks (positive)

export
main _ =
    let
        _ = println "${positive 1}"
        _ = println "${positive (0 - 1)}"
    in 0
