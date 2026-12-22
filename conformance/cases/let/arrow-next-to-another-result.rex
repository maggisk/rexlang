-- <- is for the types of Std:Result and Std:Maybe, whatever Ok, Err and Nothing mean in the module. Nothing is imported for it.
-- expect:
--   Ok 11
--   Err not 3
--   Err not 3

import Std:IO (println)
import Std:Result as R

type Result = Ok | Err String | Nothing | Just

check n = if n == 3 then R.Err "not ${n}" else R.Ok n

sum n =
    let
        a <- check n
        b <- check (a + 1)
    in R.Ok (a + b)

export
main _ =
    let
        println (sum 5)
        println (sum 3)
        println (sum 2)
    in 0
