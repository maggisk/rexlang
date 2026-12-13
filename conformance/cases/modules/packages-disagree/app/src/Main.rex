-- The app and lib each want another package called util.
-- rejects:
--   two packages called util
--   util1
--   util2

import util:Text (text)
import lib:Page (page)

export
main _ =
    let _ = page ++ text
    in 0
