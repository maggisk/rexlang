-- scale lacks an argument, so it starts nothing until it gets the numbers.
-- expect:
--   worker started
--   [10, 20]
--   worker started
--   [30]

import Std:IO (println)
import Std:List (map)
import Std:Process (spawn, receive, send, call)

-- multiplies in an actor of its own
multiply by numbers =
    let worker =
        spawn \me ->
            let _ = println "worker started"
            in
            let msg = receive me
            in match msg
                when (reply, xs) ->
                    send reply (map (\x -> x * by) xs)
    in call worker (\reply -> (reply, numbers))

trait Scale a where
    scale : [a] -> [a]

impl Scale Int where
    scale = multiply 10

export
main _ =
    let
        _ = println (show (scale [1, 2]))
        _ = println (show (scale [3]))
    in 0
