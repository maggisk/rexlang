-- 1e3 is a whole number, but a Float.
-- rejects:
--   Float
--   Int
-- shows:
--   1e3

x : Int
x = 1e3

main _ = 0
