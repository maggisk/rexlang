-- rejects:
--   largest : Ord a => a -> a -> a

largest : a -> a -> a
largest x y =
    if x >= y then
        x
    else
        y

export
main _ = 0
