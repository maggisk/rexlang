-- There is one value, so it has one type, and nothing says which.
-- rejects:
--   which impl of Parse
--   Say it in a signature
--   Int:parse

import Std:IO (println)

trait Parse a where
    parse : String -> a

impl Parse Int where
    parse _ = 42

unclear = parse "1"

export
main _ =
    let _ = println "${unclear}"
    in 0
