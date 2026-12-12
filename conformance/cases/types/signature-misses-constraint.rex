-- The signature has to say that sorting needs Ord.
-- rejects:
--   Ord a => [a] -> [a]

import Std:List (sort)

sorted : [a] -> [a]
sorted xs = sort xs

export
main _ =
    0
