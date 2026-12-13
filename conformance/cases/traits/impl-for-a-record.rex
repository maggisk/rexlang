-- A record has the impls of its type, whichever way it was made.
-- expect:
--   P1
--   P2
--   P3

import Std:IO (println)

type P = { n : Int }

impl Show P where
    show p = "P${p.n}"

next p = { p | n = p.n + 1 }

export
main _ =
    let
        _ = println (show (P 1))
        _ = println (show (P { n = 2 }))
        _ = println (show (next (P { n = 2 })))
    in 0
