-- The native definition is right. The error about the other one is at the line where it differs.
-- differs: each target has its own file
-- expect native:
--   1
-- rejects browser:
--   Host.browser.rex
--   Host.rex declares 'place' as String -> Int, so this must be Int, but it is String

import Std:IO (println)
import Host (place)

export
main _ =
    let println "${place ""}"
    in 0
