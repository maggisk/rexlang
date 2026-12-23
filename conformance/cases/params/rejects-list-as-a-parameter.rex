-- A list pattern never matches every list, so parentheses would not help.
-- rejects:
--   a parameter has to match every value, and [x] does not. Give the parameter a name, and use 'match' in the function
-- shows:
--   \[x] -> x

f = \[x] -> x

export
main _ = 0
