-- When no constructor of a type carries data, each encodes as its name.
-- expect:
--   "Todo"
--   {"id": 1, "column": "Done"}

import Std:IO (println)
import Std:Json (encodeString)

type Column = Todo | Done

type Card = { id : Int, column : Column }

export
main _ =
    let
        _ = println (encodeString Todo)
        _ = println (encodeString (Card { id = 1, column = Done }))
    in 0
