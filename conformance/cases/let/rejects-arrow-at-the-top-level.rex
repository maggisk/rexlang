-- At the top level there is nothing that an Err could end.
-- rejects:
--   '<-' cannot be used at the top level without a let that has an 'in': there is nothing that an Err or Nothing could end. Use 'match' to say what happens then. (To compare with a negative number, write x < -1)
-- shows:
--   text <- readFile

import Std:IO (readFile)

text <- readFile "a"

main _ = 0
