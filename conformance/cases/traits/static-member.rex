-- expect:
--   2cm [1cm, 3cm]

import Std:IO (println)
import Std:List (map)

type Length = Cm Int

impl Show Length where
    show l =
        match l
            when Cm n ->
                "${n}cm"

export
main _ =
    let _ = println "${Length:show (Cm 2)} ${map Length:show [Cm 1, Cm 3]}"
    in 0
