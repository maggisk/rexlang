-- A pattern in a let is in parentheses, or it could be a function with parameters. Only a record needs none.
-- rejects:
--   a pattern in a let has to be in parentheses: (...) = ...
-- shows:
--   Card n = card

type Card = Card String

nameOf card =
    let
        Card n = card
    in n

main _ = 0
