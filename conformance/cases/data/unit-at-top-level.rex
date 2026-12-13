-- What happens at top level can have any value, also ().
-- expect:
--   first
--   done

import Std:IO (println)

_ = ()

log text =
    let _ = println text
    in ()

_ = log "first"

nothing = ()

export
main _ =
    let _ = println (if nothing == () then "done" else "not done")
    in 0
