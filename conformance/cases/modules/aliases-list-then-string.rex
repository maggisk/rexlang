-- The same program as aliases-string-then-list with its imports swapped.
-- expect:
--   [2]1

import Std:IO (println)
import Std:List as L
import Std:String as S

export
main _ =
    let _ = println "${L.map (\x -> x + 1) [1]}${S.length "a"}"
    in 0
