-- expect:
--   done

import Std:IO (println)
import Std:Maybe (Just, Nothing)

type Point = { x : Int, y : Int }

export
main _ =
    let
        _ = Nothing
        _ = Just 1
        _ = Point { x = 1, y = 2 }
        _ = [1, 2]
        _ = (1, 2)
        _ = "text"
        _ = println "done"
    in 0
