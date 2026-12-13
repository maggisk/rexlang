-- rejects:
--   an impl of Show for Card can only be in Cards, the module of the type
--   show a type in two ways

import Cards (Card)

impl Show Card where
    show _ = "card"

export
main _ = 0
