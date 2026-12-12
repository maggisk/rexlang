export type Temperature = Temperature Int

format : Int -> String
format n = showInt n ++ "C"

impl Show Temperature where
    show t =
        match t
            when Temperature n ->
                format n
