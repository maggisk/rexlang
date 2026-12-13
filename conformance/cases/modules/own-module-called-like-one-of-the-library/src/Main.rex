-- The module Std.Maybe of a project is not Std:Maybe. Their constructors with one name
-- are different values, and can be used together.
-- expect:
--   Nothing true [Just 1, Nothing]

import Std:IO (println)
import Std:Maybe (Just, Nothing)
import Std.Maybe as Own

export
main _ =
    let _ = println "${Own.mine ()} ${Own.Nothing == Own.mine ()} ${[Just 1, Nothing]}"
    in 0
