-- A let is about Result or about Maybe.
-- rejects:
--   'n <- ...' passes a Nothing on, but 'text <- ...' passes an Err on. Both have to be the same type. toResult from Std:Convert makes a Result of a Maybe
-- shows:
--   n <- parseInt text

import Std:IO (readFile)
import Std:Result (Ok)
import Std:String (parseInt)

load path =
    let
        text <- readFile path
        n <- parseInt text
    in Ok n

main _ = 0
