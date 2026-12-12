-- Each turn of a loop has its own n. Reusing one variable for all turns, as a
-- loop in the generated code might, gives every function the last value.
-- expect:
--   [1, 2, 3]

import Std:IO (println)
import Std:List (map)

makers n acc =
    if n == 0 then
        acc
    else
        makers (n - 1) ((\_ -> n) :: acc)

export
main _ =
    let _ = println "${makers 3 [] |> map (\f -> f ())}"
    in 0
