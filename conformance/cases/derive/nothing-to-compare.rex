-- Nothing says what would be in these values, and it makes no difference.
-- expect:
--   true false LT
--   Nothing [Nothing] Pair { left = [], right = Nothing }

import Std:IO (println)
import Std:Maybe (Maybe, Just, Nothing)

type Pair a b = { left : a, right : b }

export
main _ =
    let
        _ = println (show (eq Nothing Nothing) ++ " " ++ show (eq [Nothing] []) ++ " " ++ show (compare [] [Nothing]))
        _ = println (show Nothing ++ " " ++ show [Nothing] ++ " " ++ show (Pair [] Nothing))
    in 0
