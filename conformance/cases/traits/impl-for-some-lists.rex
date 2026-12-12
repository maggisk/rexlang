-- The impl is found by the name of the type, so it would also run for [String].
-- rejects:
--   impl Total [a]

trait Total a where
    total : a -> Int

impl Total (List Int) where
    total xs =
        match xs
            when [] ->
                0
            when [x|rest] ->
                x + total rest

export
main _ =
    total ["a"]
