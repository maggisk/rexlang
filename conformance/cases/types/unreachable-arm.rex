-- The program runs, but the second arm can never match.
-- warns:
--   unreachable
-- expect:
--   1

import Std:IO (println)
import Std:Maybe (Just, Nothing)

f x =
    match x
        when _ ->
            1
        when Just _ ->
            2

export
main _ =
    let _ = println "${f (Just 1)}"
    in 0
