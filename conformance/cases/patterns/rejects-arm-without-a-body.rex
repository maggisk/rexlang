-- An arm does not go on to the next one.
-- rejects:
--   this arm has no body. If it does the same as the next one, write both patterns in one arm: when Red | Green ->
-- marks:
--   when Red ->
type Colour = Red | Green | Blue

type Shape = Circle Float | Dot | Label String

f colour =
    match colour
        when Red ->
        when Green ->
            1
        when _ ->
            2

main _ = 0
