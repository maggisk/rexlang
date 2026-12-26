-- A variable has one type in all alternatives.
-- rejects:
--   'x' is Float in the alternative Circle x, but String in this one. A variable has one type
-- marks:
--   x
type Colour = Red | Green | Blue

type Shape = Circle Float | Dot | Label String

f shape =
    match shape
        when Circle x | Label x ->
            1
        when _ ->
            2

main _ = 0
