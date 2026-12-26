-- In a list, | stands before the rest.
-- rejects:
--   in a list, '|' stands before the rest of it. Alternatives need parentheses there: [(Red | Green)]
-- marks:
--   [Red | Green]
type Colour = Red | Green | Blue

type Shape = Circle Float | Dot | Label String

f colours =
    match colours
        when [Red | Green] ->
            1
        when _ ->
            2

main _ = 0
