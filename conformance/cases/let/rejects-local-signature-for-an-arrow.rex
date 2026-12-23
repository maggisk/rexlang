-- rejects:
--   only a definition with '=' can have a signature, not a line with '<-'
-- shows:
--   text : String

import Std:IO (readFile)

f p =
    let
        text : String
        text <- readFile p
    in Ok text

export
main _ = 0
