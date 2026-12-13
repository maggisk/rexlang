-- rejects:
--   the body of 'quoted' needs Show a
--   quoted : Show a => a -> String

import Std:IO (println)

quoted : a -> String
quoted x = "<${x}>"

export
main _ =
    let _ = println (quoted 1)
    in 0
