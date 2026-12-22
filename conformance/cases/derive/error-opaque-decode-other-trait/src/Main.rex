-- The impl of Decode for Loaded needs another trait, and the impl of that needs the decoder of Email.
-- rejects:
--   Q cannot be decoded here, because it contains Email: Q -> mail -> Email. Email is opaque — its derived decoder would bypass the module's smart constructors. Define `impl Decode Email` in module Email to allow decoding.
-- shows:
--   println (Q:decode text)

import Std:IO (println)
import Std:Json.Decode (Decode, Decoder, decoder, map)
import Email (Email)

trait Load a where
    load : Decoder a

type Box a = Box a

impl Load (Box a) where
    load = map Box decoder

type Loaded a = Loaded a

impl Decode (Loaded a) where
    decoder = map Loaded load

type Q = { mail : Loaded (Box Email) }

text = "{\"mail\": {\"$tag\": \"Email\", \"0\": \"no address\"}}"

export
main _ =
    let _ = println (Q:decode text)
    in 0
