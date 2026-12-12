-- Functions have no Eq instance.
-- rejects:
--   Eq
--   Int -> Int

import Std:IO (println)

export
main _ =
    let
        f = \x -> x + 1
        _ = println "${f == f}"
    in 0
