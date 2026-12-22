-- A line that gives a Result would hide an error.
-- rejects:
--   this line gives Result () String, and nothing looks at it. Handle the Err with 'match', pass the Err on with _ <- ..., or ignore it with _ = ...
-- shows:
--   writeFile "a" "b"

import Std:IO (writeFile)

export
main _ =
    let
        writeFile "a" "b"
    in 0
