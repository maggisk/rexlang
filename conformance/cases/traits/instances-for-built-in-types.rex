-- Everything that is built into the language can be shown, compared and ordered.
-- expect:
--   1 2.0 a true () [(1, 2.0)]
--   (1, 2.0, 3) (1, 2, 3, 4) (1, 2, 3, 4, 5) (1, 2, 3, 4, 5, 6)
--   true true false
--   EQ LT GT LT
--   GT LT GT LT
--   true false

import Std:IO (println)

text o =
    match o
        when LT ->
            "LT"
        when EQ ->
            "EQ"
        when GT ->
            "GT"

export
main _ =
    let
        _ = println (show 1 ++ " " ++ show 2.0 ++ " " ++ show "a" ++ " " ++ show true ++ " " ++ show () ++ " " ++ show [(1, 2.0)])
        _ = println (show (1, 2.0, 3) ++ " " ++ show (1, 2, 3, 4) ++ " " ++ show (1, 2, 3, 4, 5) ++ " " ++ show (1, 2, 3, 4, 5, 6))
        _ = println "${eq () ()} ${eq (1, "a", [2.0]) (1, "a", [2.0])} ${eq (1, 2, 3, 4) (1, 2, 3, 5)}"
        _ = println "${compare () () |> text} ${compare (1, 2, 3) (1, 2, 4) |> text} ${compare (2, 2, 3, 0) (1, 2, 4, 1) |> text} ${compare [(1, "a")] [(1, "b")] |> text}"
        _ = println "${compare (1, 1, 1, 1, 2) (1, 1, 1, 1, 1) |> text} ${compare false true |> text} ${compare 2.5 2.0 |> text} ${compare "a" "b" |> text}"
        _ = println "${eq (1, 2, 3, 4, 5, 6) (1, 2, 3, 4, 5, 6)} ${eq [()] []}"
    in 0
