-- expect:
--   [6, 12, 18, 24]
--   [2, 4]

import Std:IO (println)
import Std:Stream as S

export
main _ =
    let
        _ = println "${S.from 1 |> S.map (\x -> x * 2) |> S.filter (\x -> x % 3 == 0) |> S.take 4}"
        _ = println "${S.fromList [1, 2] |> S.map (\x -> x * 2) |> S.toList}"
    in 0
