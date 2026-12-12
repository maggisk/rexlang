-- rejects:
--   non-exhaustive

type Task = { done : Bool, size : Int }

cost t =
    match t
        when Task { done = true } ->
            0

export
main _ =
    cost (Task { done = false, size = 3 })
