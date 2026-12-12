-- expect:
--   Red Rgb 1 2 3
--   [Red, Rgb 1 2 3]
--   Just 1 Nothing Just a
--   Ok 1 Err no

import Std:IO (println)
import Std:Maybe (Just, Nothing)
import Std:Result (Ok, Err)

type Color = Red | Rgb Int Int Int

export
main _ =
    let
        _ = println "${Red} ${Rgb 1 2 3}"
        _ = println "${[Red, Rgb 1 2 3]}"
        _ = println "${Just 1} ${Nothing} ${Just "a"}"
        _ = println "${Ok 1} ${Err "no"}"
    in 0
