-- The error names the file, the line and the column of what is wrong.
-- rejects:
--   PARSE ERROR
--   .rex:11:9 
--   there should be an 'else' after this
-- marks:
--   1

f x =
    if x then
        1

export
main _ =
    0
