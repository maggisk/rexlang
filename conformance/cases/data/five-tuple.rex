-- expect:
--   6
--   (1, 2, 3, 4, 5)

import Std:IO (println)

export
main _ =
    let
        t = (1, 2, 3, 4, 5)
        _ = match t
            when (a, _, _, _, e) ->
                println "${a + e}"
        _ = println "${t}"
    in 0
