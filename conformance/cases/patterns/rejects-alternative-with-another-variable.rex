-- Also if a later one has more.
-- rejects:
--   'text' is not in the alternative Circle _. All alternatives need the same variables, because the arm can use them
-- marks:
--   Circle _
type Colour = Red | Green | Blue

type Shape = Circle Float | Dot | Label String

f shape =
    match shape
        when Circle _ | Label text ->
            1
        when _ ->
            2

main _ = 0
