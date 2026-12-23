-- rejects:
--   only a name can have a signature, not a pattern
-- shows:
--   (x, y) : (Int, Int)

f p =
    let
        (x, y) : (Int, Int)
        (x, y) = p
    in x + y

export
main _ = 0
