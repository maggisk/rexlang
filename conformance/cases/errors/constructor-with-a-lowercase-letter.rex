-- A name with a lowercase letter in a pattern is a variable, so no constructor can have one.
-- rejects:
--   a constructor starts with an uppercase letter, got 'red'
-- marks:
--   red

type Color = red | Green

main _ =
    0
