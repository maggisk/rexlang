-- The module does not say what the actor stores. If each importer could choose,
-- one could store a String and another read an Int.
-- rejects:
--   'store' is not fully known

import Std:IO (println)
import Std:Process (send, call)
import Store (store, Set, Get)

cell = store

export
main _ =
    let
        _ = send cell (Set "text")
        _ = println "${1 + call cell (\from -> Get from)}"
    in 0
