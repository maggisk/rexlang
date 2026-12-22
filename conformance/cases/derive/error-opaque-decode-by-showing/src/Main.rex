-- The derived impl of Show uses one that somebody wrote, which needs the decoder of Email. It is the same with Eq, Ord and Encode.
-- rejects:
--   Q cannot be shown here, because that takes the decoder of Email: Q -> parsed -> Email. Email is opaque — its derived decoder would bypass the module's smart constructors. Define `impl Decode Email` in module Email to allow decoding.
-- shows:
--   println (Q { parsed = Parsed

import Std:IO (println)
import Std:Json.Decode (Decode, DecodeError, decodeString, decoder, map)
import Std:Result (Result)
import Email (Email)

type Parsed a = Parsed String (a -> a)

read : Decode a => Parsed a -> Result a DecodeError
read parsed =
    match parsed
        when Parsed text f ->
            decodeString (map f decoder) text

impl Show (Parsed a) where
    show p = "${read p}"

type Q = { parsed : Parsed Email }

same : Email -> Email
same email = email

export
main _ =
    let _ = println (Q { parsed = Parsed "{\"$tag\": \"Email\", \"0\": \"no address\"}" same })
    in 0
