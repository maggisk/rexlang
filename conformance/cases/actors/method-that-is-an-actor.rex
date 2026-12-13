-- Every mention of counter would start another one.
-- rejects:
--   in impl Counter Int, method 'counter' is worked out again for each use
--   start it in a definition, counterOfInt = ..., and write counter = counterOfInt here

import Std:Process (Pid, spawn, receive, send, call)

trait Counter a where
    counter : Pid (Pid Int, a)

impl Counter Int where
    counter =
        spawn \me ->
            let rec loop total =
                let
                    (reply, n) = receive me
                    _ = send reply (total + n)
                in loop (total + n)
            in loop 0

add n = call Int:counter (\me -> (me, n))

export
main _ = add 1
