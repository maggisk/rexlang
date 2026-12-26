-- try catches division and modulo by zero wherever they happen, and nothing else: also not an error
-- with the same text.
-- expect:
--   Err DivisionByZero Err ModuloByZero
--   Err ModuloByZero
--   Ok Err DivisionByZero
--   Err DivisionByZero
-- fails:
--   error: division by zero (line 30)

import Std:IO (println)
import Std:List (map)
import Std:Result (try)

type Number = Number Int

share all =
    map (\n -> 100 / n) all

inverse : Num a => a -> a -> a
inverse one n = one / n

export
main _ =
    let
        _ = println "${try (\_ -> share [1, 2, 0])} ${try (\_ -> map (\n -> 5 % n) [5, 0])}"
        _ = println "${try (\_ -> match Number (7 % 0) when Number n -> n)}"
        _ = println "${try (\_ -> try (\_ -> 1 / 0))}"
        _ = println "${try (\_ -> inverse 1 0)}"
        _ = println "${try (\_ -> 1 + error "division by zero")}"
    in 0
