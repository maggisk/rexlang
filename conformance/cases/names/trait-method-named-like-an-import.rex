-- Both names belong to the whole module, so neither hides the other.
-- rejects:
--   'length'
--   Std:List
--   the trait Shape

import Std:IO (println)
import Std:List (length)

trait Shape a where
    length : a -> Int

type Rope = Rope Int

impl Shape Rope where
    length rope =
        match rope
            when Rope n ->
                n

export
main _ =
    let _ = println "${length (Rope 3)}"
    in 0
