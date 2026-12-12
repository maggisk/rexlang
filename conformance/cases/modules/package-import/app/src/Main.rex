-- expect:
--   hello Ann
--   HELLO

import Std:IO (println)
import lib:Greeting (greet)
import lib:Text.Case as C

export
main _ =
    let
        _ = println (greet "Ann")
        _ = println (C.shout "hello")
    in 0
