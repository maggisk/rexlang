-- expect:
--   Card { id = 1, title = x }
--   Card { id = 1, title = x }
--   [Card { id = 1, title = x }]
--   (1, Just Card { id = 1, title = x })

import Std:IO (println)
import Std:Maybe (Just, Nothing)

type Card = { id : Int, title : String }

export
main _ =
    let
        card = Card { id = 1, title = "x" }
        _ = println "${card}"
        _ = println "${Card 1 "x"}"
        _ = println "${[card]}"
        _ = println "${(1, Just card)}"
    in 0
