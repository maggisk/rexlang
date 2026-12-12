-- Std:List itself imports Std:String, so importing Std:String first means
-- Std:List is loaded on top of it.
-- expect:
--   [2]1

import Std:IO (println)
import Std:String as S
import Std:List as L

export
main _ =
    let _ = println "${L.map (\x -> x + 1) [1]}${S.length "a"}"
    in 0
