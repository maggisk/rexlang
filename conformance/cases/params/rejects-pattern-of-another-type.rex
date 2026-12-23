-- rejects:
--   in the parameter (a, b): pattern type mismatch: the value is Int, but the pattern matches (a, b)
-- shows:
--   f (a, b) = a

f : Int -> Int
f (a, b) = a

export
main _ = 0
