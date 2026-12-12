-- show and interpolation agree.
-- expect:
--   [1, 2] [true] [a, b]
--   [1, 2] [true] [a, b]
--   (1, a) (1, true, ())
--   (1, a) [[1], []]
--   [] ()

import Std:IO (println)

export
main _ =
    let
        _ = println "${[1, 2]} ${[true]} ${["a", "b"]}"
        _ = println (show [1, 2] ++ " " ++ show [true] ++ " " ++ show ["a", "b"])
        _ = println "${(1, "a")} ${(1, true, ())}"
        _ = println (show (1, "a") ++ " " ++ show [[1], []])
        _ = println (show [] ++ " " ++ show ())
    in 0
