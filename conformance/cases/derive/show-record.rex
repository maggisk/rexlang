-- expect:
--   Card { id = 1, title = x }
--   [Card { id = 1, title = x }]

import Std:IO (println)

type Card = { id : Int, title : String }

export
main _ =
    let
        card = Card { id = 1, title = "x" }
        _ = println (show card)
        _ = println (show [card])
    in 0
