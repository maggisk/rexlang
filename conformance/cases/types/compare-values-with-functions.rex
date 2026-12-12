-- rejects:
--   Handler
--   Eq

type Handler = Handler String (Int -> Int)

same : Handler -> Handler -> Bool
same a b = [a] == [b]

export
main _ =
    0
