-- What a Box contains is up to whoever uses it, and here that is a function.
-- rejects:
--   no Show instance for type Int -> Int, because functions cannot be shown
-- shows:
--   show (Box next)

import Std:IO (println)

type Box a = Box a

next : Int -> Int
next n = n + 1

export
main _ =
    let _ = println (show (Box next))
    in 0
