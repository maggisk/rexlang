-- expect:
--   3C

import Std:IO (println)
import Temperature (Temperature)

export
main _ =
    let _ = println (show (Temperature 3))
    in 0
