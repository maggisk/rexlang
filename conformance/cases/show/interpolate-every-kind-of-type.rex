-- A String stands there as it is. Everything else is shown by its impl, also where the type is
-- up to the caller.
-- expect:
--   a 1 2.0 -0.0 true () [] [a, b]
--   (1, a, 2.0) Just 1 LT Err no
--   Point { x = 1, y = 2 } [Point { x = 1, y = 2 }] <Pid>
--   <1.0> <<a>> <[Just 2]>
--   a ${b} $1
--   []

import Std:IO (println)
import Std:Maybe (Maybe, Just, Nothing)
import Std:Process (spawn)
import Std:Result (Err)

type Point = { x : Int, y : Int }

quoted x = "<${x}>"

export
main _ =
    let
        text = "a"
        p = Point 1 2
        _ = println "${text} ${1} ${2.0} ${-0.0} ${true} ${()} ${[]} ${[text, "b"]}"
        _ = println "${(1, text, 2.0)} ${Just 1} ${compare 1 2} ${Err "no"}"
        _ = println "${p} ${[p]} ${spawn \_ -> ()}"
        _ = println "${quoted 1.0} ${quoted (quoted text)} ${quoted [Just 2]}"
        _ = println "${"a ${"\${b}"}"} $1"
        _ = println "${[]}"
    in 0
