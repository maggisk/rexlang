-- rejects:
--   argument 1 of 'same' must be a, but this is Int
--   The signature of 'same' has the type variable a of a signature around it, so it means the same type there
-- shows:
--   in same 1

f : a -> Int
f x =
    let
        same : a -> a
        same y = y
    in same 1

export
main _ = 0
