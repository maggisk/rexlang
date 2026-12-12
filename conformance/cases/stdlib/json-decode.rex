-- expect:
--   1 x
--   id: expected an Int

import Std:IO (println)
import Std:Json.Decode as D
import Std:Result (Ok, Err)
import Std:String (join)

type Item = { id : Int, name : String }

decoder = D.map2 Item (D.field "id" D.int) (D.field "name" D.string)

read s =
    match D.decodeString decoder s
        when Ok item ->
            "${item.id} ${item.name}"
        when Err e ->
            D.errorToString e

export
main _ =
    let
        _ = println (read "{\"id\": 1, \"name\": \"x\"}")
        _ = println (read "{\"id\": \"one\", \"name\": \"x\"}")
    in 0
