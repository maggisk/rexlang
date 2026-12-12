-- rejects:
--   String

import Std:IO (println)

export
main _ =
    let _ = println (-"abc")
    in 0
