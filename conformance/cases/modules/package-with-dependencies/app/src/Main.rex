-- lib uses util. The app does not have to know that.
-- expect:
--   HI ANN

import Std:IO (println)
import lib:Greeting (greet)

export
main _ =
    let _ = println (greet "ann")
    in 0
