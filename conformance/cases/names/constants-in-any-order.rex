-- expect:
--   hi bob 1

import Std:IO (println)
import Std:Map as M

greeting = "hi " ++ name

name = "bob"

table = M.fromList [(1, greeting)]

export
main _ =
    let _ = println (greeting ++ " ${M.size table}")
    in 0
