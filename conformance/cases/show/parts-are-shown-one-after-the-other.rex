-- Each part becomes text before the next one is worked out.
-- expect:
--   work out 1
--   show 1
--   work out 2
--   show 2
--   1 2

import Std:IO (println)

type Loud = Loud Int

impl Show Loud where
    show loud =
        match loud
            when Loud n ->
                let _ = println "show ${n}"
                in "${n}"

make n =
    let _ = println "work out ${n}"
    in Loud n

export
main _ =
    let _ = println "${make 1} ${make 2}"
    in 0
