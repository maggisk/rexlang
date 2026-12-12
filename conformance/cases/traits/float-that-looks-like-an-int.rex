-- 2.0 is a Float, though JavaScript has the same value for both.
-- expect:
--   int 2
--   float 2.0

import Std:IO (println)

trait Kind a where
    kind : a -> String

impl Kind Int where
    kind n = "int ${n}"

impl Kind Float where
    kind n = "float ${n}"

export
main _ =
    let
        _ = println (kind 2)
        _ = println (kind 2.0)
    in 0
