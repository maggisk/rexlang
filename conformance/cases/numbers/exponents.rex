-- A number with an exponent is a Float, also if it is whole. show writes very large and very small ones that way.
-- expect:
--   1e+21 1e+21 1e+21 0.0015 100000.0 -2500.0
--   true true true
--   5e-324 1.7976931348623157e+308 0.0
--   997.0 0.001 [1000.0, -0.01]
--   thousand minus tiny other
--   small 1000.0

import Std:IO (println)

kind x =
    match x
        when 1e3 ->
            "thousand"
        when 1.5E+2 ->
            "150"
        when 1e-7 ->
            "tiny"
        when _ ->
            "other"

e5 = 7

pick n =
    if n < 1e3 then "small" else "large"

export
main _ =
    let
        println "${1e21} ${1E21} ${1e+21} ${1.5e-3} ${1_0e0_4} ${-2.5e3}"
        println "${1e3 == 1000.0} ${1.e2 == 100.0} ${1e21 == 1000000000000000000000.0}"
        println "${5e-324} ${1.7976931348623157e308} ${1e-400}"
        println "${1e3-3e0} ${1 |> (\n -> 1e-3)} ${[1e3, -1e-2]}"
        println "${kind 1000.0} minus ${kind 0.0000001} ${kind (-1000.0)}"
        println "${pick 9.99e2} ${if e5 == 7then 1e3else 2e3}"
    in 0
