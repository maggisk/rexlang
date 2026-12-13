-- An app can give a package another name than the package gives itself.
-- expect:
--   open

import Std:IO (println)
import storage:Db (status)

export
main _ =
    let _ = println status
    in 0
