-- From Decode to Show, through a derived impl of that, and back to Decode.
-- rejects:
--   Q cannot be decoded here, because it contains Email: Q -> last -> parsed -> Email. Email is opaque — its derived decoder would bypass the module's smart constructors. Define `impl Decode Email` in module Email to allow decoding.
-- shows:
--   println (isOk (Q:decode "{}"))

import Std:IO (println)
import Std:Json.Decode (Decode, Decoder, decoder, map, succeed)
import Std:Result (isOk)
import Email (Email)

type Parsed a = Parsed (Decoder a)

name : Decode a => Parsed a -> String
name p =
    let _ = [p, Parsed decoder]
    in "Parsed"

impl Show (Parsed a) where
    show p = name p

type R = { parsed : Parsed Email }

type Named a = Named [a]

shown : Show a => Named a -> Named a
shown n =
    match n
        when Named all ->
            if "${all}" == "" then
                Named []
            else
                n

impl Decode (Named a) where
    decoder = map shown (succeed (Named []))

type Q = { last : [Named R] }

export
main _ =
    let _ = println (isOk (Q:decode "{}"))
    in 0
