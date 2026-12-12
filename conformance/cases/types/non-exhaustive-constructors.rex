-- rejects:
--   non-exhaustive
--   Blue

type Color = Red | Green | Blue

code c =
    match c
        when Red ->
            1
        when Green ->
            2

export
main _ =
    code Blue
