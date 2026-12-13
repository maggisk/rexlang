-- expect:
--   looked at a box
--   box

import Std:IO (println)

type Box = Box

impl Show Box where
    show _ =
        let _ = println "looked at a box"
        in "box"

export
main _ =
    let _ = println (show Box)
    in 0
