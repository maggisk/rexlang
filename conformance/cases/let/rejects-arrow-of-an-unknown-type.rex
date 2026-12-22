-- Nothing says whether get gives a Result or a Maybe.
-- rejects:
--   nothing says here whether the right side of 'x <- ...' is a Result or a Maybe. Say it in a signature for 'load', or use 'match' instead
-- shows:
--   x <- get 1

import Std:Result (Ok)

load get =
    let x <- get 1
    in Ok x

main _ = 0
