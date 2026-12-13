-- An impl can do something before it gets the value. That works in a string too.
-- expect:
--   once more
--   card card
--   once more
--   [card]

import Std:IO (println)

type Card = Card

impl Show Card where
    show =
        let _ = println "once more"
        in \_ -> "card"

text x = "${x}"

export
main _ =
    let
        _ = println ("card " ++ "${Card}")
        _ = println (text [Card])
    in 0
