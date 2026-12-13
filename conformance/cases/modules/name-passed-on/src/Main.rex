-- A module can export what it imports. It stays the same thing.
-- expect:
--   6 2

import Std:IO (println)
import All (double, Size, Small)
import Numbers as N

export
main _ =
    let
        size = match Small
            when N.Small ->
                2
            when N.Large ->
                3
        _ = println "${double 3} ${size}"
    in 0
