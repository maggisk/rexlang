-- rejects:
--   type annotation mismatch for 'same': declared a -> a, so this must be a, but it is Int
--   The signature lets a be any type, but the code only works if it is Int
-- shows:
--   same y = 1

f _ =
    let
        same : a -> a
        same y = 1
    in same 1

export
main _ = 0
