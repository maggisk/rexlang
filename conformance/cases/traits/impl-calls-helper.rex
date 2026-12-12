-- expect:
--   [1|2|3]

import Std:IO (println)
import Std:String (join)
import Std:List (map)

type Stack = Stack [Int]

render xs = "[" ++ join "|" (map showInt xs) ++ "]"

impl Show Stack where
    show s =
        match s
            when Stack xs ->
                render xs

export
main _ =
    let _ = println (show (Stack [1, 2, 3]))
    in 0
