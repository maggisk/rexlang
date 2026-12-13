-- A value of an external type shows as the name of the type.
-- expect:
--   <Pid> [<Pid>, <Pid>]
--   Room { owner = <Pid>, guests = [] }

import Std:IO (println)
import Std:Process (Pid, spawn, receive)

type Room = { owner : Pid Int, guests : [Pid String] }

waiting : () -> Pid Int
waiting _ = spawn \me ->
    let n = receive me
    in ()

export
main _ =
    let
        pid = waiting ()
        _ = println (show pid ++ " " ++ show [pid, pid])
        _ = println (show (Room { owner = pid, guests = [] }))
    in 0
