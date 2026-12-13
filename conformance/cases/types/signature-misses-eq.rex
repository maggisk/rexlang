-- rejects:
--   the body of 'contains' needs Eq a, but its signature does not say so
--   contains : Eq a => a -> [a] -> Bool
-- shows:
--   contains : a -> [a] -> Bool

contains : a -> [a] -> Bool
contains x xs =
    match xs
        when [] ->
            false
        when [first|rest] ->
            first == x || contains x rest

export
main _ = 0
