-- A written decoder can use itself without a function around it, if what it uses only looks for it when there is something to decode: the
-- derived decoder of Maybe, or an impl that is written that way.
-- expect:
--   Ok T 1 Just T 2 Nothing
--   Err DecodeError { path = [next, 0, n], message = expected an Int, value = JStr x }
--   Ok N 1 Later [N 2 Later [], N 3 Later []]

import Std:IO (println)
import Std:Json.Decode (Decode, Decoder, andThen, decodeString, decoder, field, int, list, map, map2, succeed)
import Std:Maybe (Maybe)

type T = T Int (Maybe T)

impl Decode T where
    decoder = map2 T (field "n" int) (field "next" decoder)

type Later a = Later [a]

impl Decode (Later a) where
    decoder = succeed () |> andThen (\_ -> map Later (list decoder))

type N = N Int (Later N)

impl Decode N where
    decoder = map2 N (field "n" int) (field "all" decoder)

export
main _ =
    let
        _ = println (T:decode "{\"n\": 1, \"next\": {\"$tag\": \"Just\", \"0\": {\"n\": 2, \"next\": \"Nothing\"}}}")
        _ = println (T:decode "{\"n\": 1, \"next\": {\"$tag\": \"Just\", \"0\": {\"n\": \"x\", \"next\": \"Nothing\"}}}")
        _ = println (N:decode "{\"n\": 1, \"all\": [{\"n\": 2, \"all\": []}, {\"n\": 3, \"all\": []}]}")
    in 0
