-- expect:
--   2024-02-29

import Std:IO (println)
import Std:DateTime as DT

export
main _ =
    let _ = println (DT.format "YYYY-MM-DD" (DT.fromMillis 1709164800000))
    in 0
