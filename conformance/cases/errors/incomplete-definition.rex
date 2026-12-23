-- What is missing at the end of a definition is reported there, and not at the next one.
-- rejects:
--   there should be a ']' after this
--   something is missing after this
--   there should be a type after this
-- marks:
--   2
--   +
--   ->

numbers = [1, 2

sum a b =
    a +

next : Int ->
next n = n + 1

main _ =
    0
