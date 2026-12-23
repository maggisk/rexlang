-- rejects:
--   the pattern in this let does not match every value, for example not Task { name = "" }. Use 'match' to say what happens then
-- shows:
--   Task { name = "a" } = task

type Task = { name : String }

nameOf task =
    let
        Task { name = "a" } = task
    in 1

main _ = 0
