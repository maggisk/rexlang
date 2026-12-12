-- expect:
--   10 4.0
--   24 3.75

import Std:IO (println)
import Std:List (sum, product)

export
main _ =
    let
        _ = println "${sum [1, 2, 3, 4]} ${sum [1.5, 2.5]}"
        _ = println "${product [1, 2, 3, 4]} ${product [1.5, 2.5]}"
    in 0
