-- Sorting does not use stack for each element.
-- expect:
--   1000000 true

import Std:IO (println)
import Std:List (foldl, length, map, range, sort)

export
main _ =
    let
        sorted = range 0 1000000 |> map (\n -> n * 7919 % 1000003) |> sort
        (isRight, _) = foldl (\state n -> let (ok, before) = state in (ok && before < n, n)) (true, -1) sorted
        _ = println "${length sorted} ${isRight}"
    in 0
