import Std:List (reverse)

twice n = n + n

version = 1

external checked : Int -> Result Int String

check = checked

collect f = f (\x xs -> x :: xs) |> reverse
