-- What comes after <- is at the end of the function, so a loop with it takes no stack.
-- expect:
--   Ok 1000000
--   Err stop at 999999
--   Just 1000000
--   Ok 1000000

import Std:IO (println)
import Std:Maybe (Maybe, Just, Nothing)
import Std:Result (Result, Ok, Err)

step : Int -> Int -> Result Int String
step end n = if n == end then Err "stop at ${n}" else Ok (n + 1)

count end n =
    if n == 1_000_000 then
        Ok n
    else
        let next <- step end n
        in count end next

countMaybe n =
    if n == 1_000_000 then
        Just n
    else
        let next <- Just (n + 1)
        in countMaybe next

even n =
    let
        println |> ignore
        m <- step (-1) n
    in
    if m == 1_000_000 then
        Ok m
    else
        odd m

ignore _ = ()

odd n =
    let m <- step (-1) n
    in even m

export
main _ =
    let
        println (count (-1) 0)
        println (count 999_999 0)
        println (countMaybe 0)
        println (even 1)
    in 0
