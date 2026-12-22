-- A let passes one type of error on.
-- rejects:
--   the errors of 'text <- ...' and 'n <- ...' have different types: String and Int. A let passes one type of error on. mapErr from Std:Result converts an error
-- shows:
--   n <- check text

import Std:IO (readFile)
import Std:Result (Result, Ok, Err)

check : String -> Result Int Int
check _ = Err 1

load path =
    let
        text <- readFile path
        n <- check text
    in Ok n

main _ = 0
