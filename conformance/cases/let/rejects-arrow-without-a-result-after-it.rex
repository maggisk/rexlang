-- What comes after <- has to be a Result too.
-- rejects:
--   'text <- ...' passes an Err on, so what comes after it has to give a Result too, but this is String. Should it be Ok ...?
-- shows:
--   in text

import Std:IO (readFile)

load path =
    let text <- readFile path
    in text

main _ = 0
