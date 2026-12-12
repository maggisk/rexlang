-- expect:
--   by name
--   by alias

import Std:IO (println)
import Std:IO as IO

export
main _ =
    let
        _ = println "by name"
        _ = IO.println "by alias"
    in 0
