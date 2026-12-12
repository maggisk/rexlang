-- expect:
--   2 0

import Std:IO (println)
import Pages.A as A

size msg =
    match msg
        when A.Click n ->
            n
        when A.Other ->
            0

export
main _ =
    let _ = println "${size (A.Click 2)} ${size A.Other}"
    in 0
