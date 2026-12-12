-- Nothing says whether an Int or a Bool is wanted.
-- rejects:
--   which impl
--   parse

import Std:IO (println)

trait Parse a where
    parse : String -> a

impl Parse Int where
    parse _ = 1

impl Parse Bool where
    parse _ = true

export
main _ =
    let _ = println (show (parse "one"))
    in 0
