-- The way goes through a derived impl, which nobody can see in the source.
-- rejects:
--   the constant title is defined through itself: title -> show of impl Show Deck -> show of impl Show Card -> title

type Deck = Deck Card

type Card = Card Int

title = "deck ${Deck (Card 1)}"

impl Show Card where
    show _ = title ++ "card"

export
main _ = 0
