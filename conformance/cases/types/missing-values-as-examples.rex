-- rejects:
--   Task { done = false }, [h|t]

type Task = { done : Bool, size : Int }

f task rest =
    match (task, rest)
        when (Task { done = true }, _) ->
            1
        when (_, []) ->
            2

export
main _ =
    0
