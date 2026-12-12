-- expect:
--   2 3

import Std:IO (println)
import Std:List (length)
import Std:String as S

export
main _ =
    let _ = println "${length [1, 2]} ${S.length "abc"}"
    in 0
