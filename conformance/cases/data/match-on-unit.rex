-- A match with () only runs something for its effect.
-- expect:
--   effect
--   true

import Std:IO (println)

effect _ =
    let _ = println "effect"
    in ()

run x =
    match effect x
        when () ->
            true

export
main _ =
    let _ = println "${run 1}"
    in 0
