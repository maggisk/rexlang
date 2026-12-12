-- expect:
--   42 [2, 4]

import Std:IO (println)
import Numbers (double)
import Lib.Lists as Lists

export
main _ =
    let _ = println "${double 21} ${Lists.doubleAll [1, 2]}"
    in 0
