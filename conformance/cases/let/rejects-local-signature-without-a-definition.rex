-- rejects:
--   there is a signature for 'x', but no definition right below it
-- shows:
--   x : Int

f _ =
    let
        x : Int
    in 1

export
main _ = 0
