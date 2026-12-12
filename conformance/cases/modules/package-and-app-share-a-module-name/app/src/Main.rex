-- Both the app and lib have a module Html. Each uses its own.
-- expect:
--   from lib, from app

import Std:IO (println)
import lib:Page (page)
import Html (origin)

export
main _ =
    let _ = println (page ++ ", " ++ origin)
    in 0
