-- later = label is in another module, which does not know the impl that does something before
-- it has all arguments.
-- expect:
--   once
--   dog 1
--   dog 2

import Std:IO (println)
import Lib (Label, label, later)

type Dog = Dog

impl Label Dog where
    label _ =
        let _ = println "once"
        in \n -> "dog ${n}"

export
main _ =
    let f = later Dog
    in
    let _ = println (f 1)
    in
    let _ = println (f 2)
    in 0
