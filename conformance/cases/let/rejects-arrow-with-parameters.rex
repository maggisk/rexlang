-- f x <- e is nothing.
-- rejects:
--   'f <- ...' takes the value out of a Result or a Maybe, so it has no parameters. For a function, write '=' in place of '<-'
-- shows:
--   f x <- 

import Std:Maybe (Just)

export
main _ =
    let
        f x <- Just x
    in 0
