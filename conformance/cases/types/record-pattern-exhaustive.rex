-- expect:
--   0 3

import Std:IO (println)

type Task = { done : Bool, size : Int }

cost t =
    match t
        when Task { done = true } ->
            0
        when Task { done = false, size = n } ->
            n

export
main _ =
    let _ = println "${cost (Task { done = true, size = 3 })} ${cost (Task { done = false, size = 3 })}"
    in 0
