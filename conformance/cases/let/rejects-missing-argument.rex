-- A line that lacks an argument does nothing.
-- rejects:
--   this line does nothing, because it only gives a function: a -> (). Is an argument missing? If not, ignore it with _ = ...
-- shows:
--   send pid

import Std:Process (spawn, send)

export
main _ =
    let
        pid = spawn \_ -> ()
        send pid
    in 0
