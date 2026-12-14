-- The error names the function, its module and the target, and shows where the program uses it.
-- expect native:
--   Err
-- rejects browser:
--   Std:IO.readFile is not available on the browser target
--   main → settings → Std:IO.readFile
--   main.native.rex
-- shows:
--   match readFile "no such file"
-- differs: step 3d of the plan, what a target does not have is a compile error

import Std:IO (println, readFile)
import Std:Result (Ok, Err)

-- Nothing uses this one, so it is not the place to name
other = \_ -> readFile "other"

settings _ =
    match readFile "no such file"
        when Ok _ ->
            "Ok"
        when Err _ ->
            "Err"

export
main _ =
    let _ = println (settings ())
    in 0
