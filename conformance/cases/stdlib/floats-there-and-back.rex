-- parseFloat reads every Float that show writes, and it is the same one. Very large and very small ones have an exponent.
-- expect:
--   20000 of 20000
--   5e-324 1.7976931348623157e+308 -1e-7 1e+21

import Std:IO (println)
import Std:List (filter, indexedMap, length)
import Std:Maybe (Just, withDefault)
import Std:Random (rngMake, rngFloat, rngList)
import Std:String (parseFloat)

-- a number times ten to the power of n
scaled : Int -> Float -> Float
scaled n x =
    if n == 0 then
        x
    else if n < 0 then
        scaled (n + 1) (x / 10.0)
    else
        scaled (n - 1) (x * 10.0)

isSame x = parseFloat (show x) == Just x

export
main _ =
    let
        (floats, _) = rngList 20000 rngFloat (rngMake 7)
        numbers = indexedMap (\i x -> scaled (i % 620 - 320) (if i % 2 == 0 then x else -x)) floats
        _ = println "${numbers |> filter isSame |> length} of ${length numbers}"
        read text = withDefault 0.0 (parseFloat text)
        _ = println "${read "5e-324"} ${read "1.7976931348623157e308"} ${read "-0.0000001"} ${read "1000000000000000000000"}"
    in 0
