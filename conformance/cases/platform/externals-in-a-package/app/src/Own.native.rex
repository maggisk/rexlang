import Std:Result (Ok, Err)
import Std:List (reverse)

export external twice : Int -> Int

external version : Int

check n = if n > 0 then Ok n else Err "nothing"

collect f = reverse (f (\x xs -> x :: xs))
