-- Object keys keep their order.
-- expect:
--   {"b": 1.0, "a": [1.0, 2.5, null, true], "s": "x\ny\"z\\"}
--   {"big": 12345678901.0}
--   not JSON

import Std:IO (println)
import Std:Json (parse, stringify, JObj, JNum)
import Std:Result (Ok, Err)

roundTrip s =
    match parse s
        when Ok json ->
            stringify json
        when Err _ ->
            "not JSON"

export
main _ =
    let
        _ = println (roundTrip "{\"b\":1,\"a\":[1,2.5,null,true],\"s\":\"x\\ny\\\"z\\\\\"}")
        _ = println (stringify (JObj [("big", JNum 12345678901.0)]))
        _ = println (roundTrip "{bad")
    in 0
