-- A constant whose type follows from its uses has one value, so what it does
-- happens once.
-- expect:
--   reading
--   84
--   reading
--   [42, 1]

import Std:IO (println)

trait Parse a where
    parse : String -> a

impl Parse Int where
    parse _ = 42

impl Parse Bool where
    parse _ = true

read text =
    let _ = println "reading"
    in text

export
main _ =
    let
        twice =
            let n = parse (read "x")
            in n + n
        _ = println (show twice)
        flag = parse (read "y")
        _ = println (show [if flag then parse "a" else 0, if flag then 1 else 2])
    in 0
