-- expect:
--   true

import Std:IO (println)
import Std:Json (encodeString)
import Std:Maybe (Maybe, Just, Nothing)
import Std:Result (Ok, Err)

type Column = Todo | Doing Int

type Card = { id : Int, title : String, column : Column, note : Maybe String }

export
main _ =
    let
        card = Card { id = 1, title = "x", column = Doing 2, note = Nothing }
        _ = println "${Card:decode (encodeString card) == Ok card}"
    in 0
