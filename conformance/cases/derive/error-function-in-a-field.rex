-- rejects:
--   Config has no Eq, because its field onClick is a function. Write an impl of Eq for Config, or compare something else
-- shows:
--   eq config config

import Std:IO (println)

type Config = { name : String, onClick : Int -> Int }

export
main _ =
    let
        config = Config { name = "a", onClick = \x -> x }
        _ = println (show (eq config config))
    in 0
