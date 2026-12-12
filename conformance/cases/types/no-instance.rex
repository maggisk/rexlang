-- rejects:
--   Ord
--   Int -> Int

import Std:List (sort)

export
main _ =
    let _ = sort [\x -> x + 1]
    in 0
