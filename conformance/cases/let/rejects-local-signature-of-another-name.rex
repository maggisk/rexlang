-- rejects:
--   there is a signature for 'size', but the next line defines 'sise'
-- shows:
--   size : Int

f _ =
    let
        size : Int
        sise = 1
    in 1

export
main _ = 0
