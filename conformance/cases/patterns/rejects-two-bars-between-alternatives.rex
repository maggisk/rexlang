-- Not as in a condition.
-- rejects:
--   alternatives have one '|' between them: Red | Green
-- marks:
--   ||
type Colour = Red | Green | Blue

type Shape = Circle Float | Dot | Label String

f colour =
    match colour
        when Red || Green ->
            1
        when _ ->
            2

main _ = 0
