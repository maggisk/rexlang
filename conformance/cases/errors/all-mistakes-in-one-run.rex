-- One run shows every mistake that does not come from another one. 'twice' uses 'price', which has no type because
-- of the mistake in it, so nothing is said about 'twice'.
-- rejects:
--   (+) works on Int and Float, but this is String. Use ++ to join strings
--   argument 1 of 'not' must be Bool, but this is Int
--   record 'Point' has no field 'z'
-- marks:
--   "1"
--   2
--   z

type Point = { x : Int, y : Int }

price = 1 + "1"

twice = price * 2

wrong = not 2

move : Point -> Point
move p =
    { p | x = 1, z = 2 }

main _ =
    0
