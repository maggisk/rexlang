-- expect:
--   Err ModuloByZero

import Std:IO (println)
import Std:Result (try)

modulo a b = a % b

export
main _ =
    let _ = println "${try (\_ -> modulo 4 0)}"
    in 0
