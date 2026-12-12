-- expect:
--   [16, 26]
--   7
--   [2, 3]
--   9

import Std:IO (println)
import Std:List (map)

add3 a b c = a + b + c

type Op = { run : Int -> Int }

export
main _ =
    let
        _ = println "${[10, 20] |> map (add3 1) |> map (\f -> f 5)}"
        compose = \f g x -> f (g x)
        _ = println "${compose (\x -> x + 1) (\x -> x * 2) 3}"
        step = 1
        _ = println "${map (\x -> x + step) [1, 2]}"
        op = Op { run = \x -> x * x }
        run = op.run
        _ = println "${run 3}"
    in 0
