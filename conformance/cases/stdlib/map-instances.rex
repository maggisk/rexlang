-- What counts is what is in a map, whatever order it was added in.
-- expect:
--   true false false
--   EQ LT GT
--   GT LT true
--   Map [(1, a), (2, b)] Map []
--   one 2.0
--   true

import Std:IO (println)
import Std:Map as M
import Std:Maybe (Just, withDefault)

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
        ab = M.fromList [(1, "a"), (2, "b")]
        ba = M.fromList [(2, "b"), (1, "a")]
        a = M.fromList [(1, "a")]
        _ = println "${eq ab ba} ${eq ab a} ${eq ab (M.fromList [(1, "a"), (2, "c")])}"
        _ = println "${compare ab ba |> text} ${compare a ab |> text} ${compare ab a |> text}"
        -- the first key decides, and not how many there are
        _ = println "${compare (M.fromList [(2, 1)]) (M.fromList [(1, 1), (2, 1)]) |> text} ${compare (M.fromList [(1, 1), (9, 9)]) (M.fromList [(2, 1)]) |> text} ${M.fromList [(2, 1)] > M.fromList [(1, 5), (2, 1)]}"
        _ = println (show ab ++ " " ++ show (M.remove 1 a))
        keys = M.fromList [(ab, "one"), (a, "two")]
        _ = println ((M.lookup ba keys |> withDefault "none") ++ " " ++ show (M.fromList [(1, 2.0)] |> M.lookup 1 |> withDefault 0.0))
        _ = println (show (eq (M.fromList [((1, "x"), [1])]) (M.fromList [((1, "x"), [1])])))
    in 0
