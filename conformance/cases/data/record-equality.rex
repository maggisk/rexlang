-- expect:
--   true false
--   true

import Std:IO (println)

type Point = { x : Int, tags : [String] }

export
main _ =
    let
        p = Point { x = 1, tags = ["a"] }
        _ = println "${p == Point { x = 1, tags = ["a"] }} ${p == { p | x = 2 }}"
        -- The type name is also a function that takes the fields in order.
        _ = println "${p == Point 1 ["a"]}"
    in 0
