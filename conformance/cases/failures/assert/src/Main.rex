-- An assert outside of tests says where it is.
-- expect:
--   1
-- fails:
--   assert failed at line 14

import Std:IO (println)
import Checks (positive)

export
main _ =
    let
        _ = println "${positive 1}"
        _ = assert (positive 2 == 3)
        _ = println "after"
    in 0
