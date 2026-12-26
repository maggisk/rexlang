-- A parameter with alternatives has parentheses.
-- rejects:
--   a pattern needs parentheses to be a parameter: (Red | Green | Blue)
-- marks:
--   Red
type Colour = Red | Green | Blue

type Shape = Circle Float | Dot | Label String

f = \Red | Green | Blue -> 1

main _ = 0
