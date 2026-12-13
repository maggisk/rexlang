-- They are shown from left to right, like those of any other type.
-- expect:
--   show 1
--   show 2
--   show 3
--   show 4
--   T 1 T 2 End 3 4

import Std:IO (println)

type Loud = Loud Int

impl Show Loud where
    show loud =
        match loud
            when Loud n ->
                let _ = println "show ${n}"
                in "${n}"

type T = End | T Loud T Loud

export
main _ =
    let _ = println (T (Loud 1) (T (Loud 2) End (Loud 3)) (Loud 4))
    in 0
