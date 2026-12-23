-- rejects:
--   a field comes directly after the ')', without a space: (...).name
-- shows:
--   (id task) .name

type Task = { name : String }

id x = x

name task = (id task) .name

main _ = 0
