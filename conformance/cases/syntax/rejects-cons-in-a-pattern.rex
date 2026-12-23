-- The error has the names of the program.
-- rejects:
--   a list is taken apart with [first | others], not with '::'
-- shows:
--   when first :: others ->

sum list =
    match list
        when [] ->
            0
        when first :: others ->
            first + sum others

main _ = 0
