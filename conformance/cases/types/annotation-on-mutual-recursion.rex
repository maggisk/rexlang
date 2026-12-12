-- rejects:
--   String
--   Bool

isEven : Int -> String
isEven n =
    if n == 0 then
        true
    else
        isOdd (n - 1)

isOdd : Int -> Bool
isOdd n =
    if n == 0 then
        false
    else
        isEven (n - 1)

export
main _ =
    0
