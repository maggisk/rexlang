-- warns:
--   main.rex:15
--   unreachable
-- expect:
--   1

import Std:IO (println)

type Task = { done : Bool, size : Int }

f task =
    match task
        when Task { done = true } ->
            1
        when Task { done = true, size = 2 } ->
            2
        when _ ->
            3

export
main _ =
    let _ = println "${f (Task { done = true, size = 2 })}"
    in 0
