-- title is worked out with the impl for Card, which needs title. The message shows the way.
-- rejects:
--   the constant title is defined through itself
--   title -> describe -> show of impl Show Card -> heading -> title
--   title _ = ...

import Std:IO (println)

type Card = Card

title = describe Card

describe x = "<" ++ show x ++ ">"

impl Show Card where
    show _ = heading "card"

heading text = title ++ text

export
main _ =
    let _ = println title
    in 0
