-- Impls apply everywhere, also without an import of the module that has them.
-- expect:
--   a dot

import Std:IO (println)
import Drawing (dot)

export
main _ =
    let _ = println (show dot)
    in 0
