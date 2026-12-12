-- Sending never blocks, however many messages are unread.
-- expect:
--   sent

import Std:IO (println)
import Std:Process (spawn, send)

fill pid n =
    if n == 0 then
        ()
    else
        let _ = send pid n
        in fill pid (n - 1)

export
main _ =
    let
        pid = spawn \_ -> ()
        _ = fill pid 2000
        _ = println "sent"
    in 0
