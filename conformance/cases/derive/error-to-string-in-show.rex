-- toString, print and println are nothing but show.
-- rejects:
--   in impl Show Card, 'show' uses 'toString' for the values that it gets
-- shows:
--   show card = "a " ++ toString card

import Std:IO (println)
import Std:String (toString)

type Card = Card Int

impl Show Card where
    show card = "a " ++ toString card

export
main _ =
    let _ = println (Card 1)
    in 0
