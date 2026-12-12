-- lib:Page imports Html, another module of the same package.
-- expect:
--   <p>hi</p>

import Std:IO (println)
import lib:Page (page)

export
main _ =
    let _ = println (page "hi")
    in 0
