-- All alternatives have the same variables.
-- rejects:
--   'r' is not in the alternative Dot. All alternatives need the same variables, because the arm can use them
-- marks:
--   Dot
type Colour = Red | Green | Blue

type Shape = Circle Float | Dot | Label String

f shape =
    match shape
        when Circle r | Dot ->
            1
        when _ ->
            2

main _ = 0
