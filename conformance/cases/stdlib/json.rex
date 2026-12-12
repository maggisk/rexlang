-- Object keys keep their order. Whole numbers have no decimal point.
-- expect:
--   {"b": 1, "a": [1, 2.5, null, true], "s": "x\ny\"z\\"}
--   [25, 0, -3, 1.5, 12345678901]
--   not JSON

import Std:IO (println)
import Std:Json (parse, stringify, JArr, JNum)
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
        _ = println (stringify (JArr [JNum 25.0, JNum 0.0, JNum (0.0 - 3.0), JNum 1.5, JNum 12345678901.0]))
        _ = println (roundTrip "{bad")
    in 0
