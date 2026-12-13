-- The derived impls of an opaque type work everywhere.
-- expect:
--   Money 5
--   true false LT
--   Price { money = Money 5 }

import Std:IO (println)
import Money (Money, euros)

type Price = { money : Money }

export
main _ =
    let
        _ = println (show (euros 5))
        _ = println (show (eq (euros 5) (euros 5)) ++ " " ++ show (eq (euros 5) (euros 6)) ++ " " ++ show (compare (euros 5) (euros 6)))
        _ = println (show (Price (euros 5)))
    in 0
