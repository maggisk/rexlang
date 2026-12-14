-- A message that comes before the time is over counts, also if its actor only gets its turn later. In a browser
-- another actor is busy until then.
-- expect:
--   Just 1 Nothing

import Std:IO (println)
import Std:Process (Pid, spawn, send, receive, receiveTimeout, call)

idle : Pid ()
idle = spawn \me ->
    let rec loop _ =
        let _ = receive me
        in loop ()
    in loop ()

count : Int -> Int -> Int
count n total = if n == 0 then total else count (n - 1) (total + n % 3)

busy = spawn \me ->
    let n = receive me
    in count n 0

export
main _ =
    let
        text = call idle \reply ->
            let
                waits = spawn \me ->
                    let
                        first = receiveTimeout me 200
                        second = receiveTimeout me 1
                    in send reply "${first} ${second}"
                _ = spawn \me ->
                    let
                        _ = receiveTimeout me 5
                        _ = send busy 600000000
                    in send waits 1
            in ()
        _ = println text
    in 0
