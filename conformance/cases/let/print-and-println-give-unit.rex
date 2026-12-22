-- print and println give (), and not what they got.
-- expect:
--   a()
--   1
--   [(), ()]
--   true

import Std:IO (print, println)
import Std:List (map)

export
main _ =
    let
        println (print "a")
        nothing = println 1
        [2, 3] |> map (\_ -> nothing) |> println
        println (nothing == ())
    in 0
