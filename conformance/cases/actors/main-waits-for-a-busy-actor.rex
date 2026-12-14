-- main asks again and again, and each answer takes some work. In the meantime many short actors start and end. So there is always
-- somebody who can do something, and main waits.
-- expect:
--   done 200

import Std:IO (println)
import Std:Process (Pid, spawn, send, receive, call)

work : Int -> Int -> Int
work n total = if n == 0 then total else work (n - 1) (total + n % 3)

-- starts n actors that do a little and end
burst : Int -> ()
burst n =
    if n == 0 then
        ()
    else
        let _ = spawn \_ -> work 50 0
        in burst (n - 1)

worker = spawn \me ->
    let rec loop _ =
        let
            (reply, n) = receive me
            _ = burst 10000
            _ = send reply (n + 1)
        in loop ()
    in loop ()

ask : Int -> Int
ask n =
    if n >= 200 then
        n
    else
        ask (call worker (\reply -> (reply, n)))

export
main _ =
    let _ = println "done ${ask 0}"
    in 0
