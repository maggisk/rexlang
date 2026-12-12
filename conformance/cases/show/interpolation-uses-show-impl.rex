-- expect:
--   2cm
--   2cm
--   [2cm]
--   (2cm, Just 2cm)

import Std:IO (println)
import Std:Maybe (Just, Nothing)

type Length = Cm Int

impl Show Length where
    show l =
        match l
            when Cm n ->
                "${n}cm"

export
main _ =
    let
        _ = println (show (Cm 2))
        _ = println "${Cm 2}"
        _ = println "${[Cm 2]}"
        _ = println "${(Cm 2, Just (Cm 2))}"
    in 0
