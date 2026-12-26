-- Alternatives count like arms.
-- rejects:
--   Blue
-- marks:
--   match colour
type Colour = Red | Green | Blue

type Shape = Circle Float | Dot | Label String

f colour =
    match colour
        when Red | Green ->
            1

main _ = 0
