-- main gives an Int, so it cannot pass an error on.
-- rejects:
--   'text <- ...' passes an Err on, so this let has to give a Result, but here it must be Int. Handle the Err with 'match', or change that to a Result and end with Ok ...
-- shows:
--   text <- readFile

import Std:IO (println, readFile)

main : [String] -> Int
main _ =
    let
        text <- readFile "a"
        println text
    in 0
