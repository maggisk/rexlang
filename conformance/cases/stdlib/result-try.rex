-- expect:
--   Err DivisionByZero
--   Ok 2

import Std:IO (println)
import Std:Result (try, Ok, Err)

divide a b = a / b

export
main _ =
    let
        _ = println "${try (\_ -> divide 4 0)}"
        _ = println "${try (\_ -> divide 4 2)}"
    in 0
