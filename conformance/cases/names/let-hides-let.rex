-- expect:
--   2
--   outer

import Std:IO (println)

export
main _ =
    let x = 1
    in let x = x + 1
    in let _ = println "${x}"
    in let name = "outer"
    in let _ = (\name -> name) "inner"
    in let _ = println name
    in 0
