-- A pattern in a let is in parentheses, or it would be a function with parameters.
-- rejects:
--   a pattern in a let has to be in parentheses: (...) = ...
-- shows:
--   Task { name = n } = task

type Task = { name : String }

nameOf task =
    let
        Task { name = n } = task
    in n

main _ = 0
