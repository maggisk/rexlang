-- What the function gives is only known from the arm below, and the error is still about the line.
-- rejects:
--   this line gives Result Int String, and nothing looks at it. Handle the Err with 'match', pass the Err on with _ <- ..., or ignore it with _ = ...
-- shows:
--   go rest

import Std:IO (println)
import Std:Result (Ok, Err)

go xs =
    match xs
        when [x|rest] ->
            let
                println x
                go rest
            in Ok 1
        when [] ->
            Err "empty"

export
main _ =
    let println (go [1])
    in 0
