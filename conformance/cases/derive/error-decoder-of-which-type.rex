-- If nothing decides the type of what is decoded, there is no decoder for it.
-- rejects:
--   cannot tell which impl of Decode 'decoder' needs here: its type is Decoder _, and nothing says what _ is
--   Use a definition at top level here, with a signature that says it, or write Type:decoder, such as Card:decoder
-- shows:
--   match decodeString decoder text

import Std:Json.Decode (decodeString, decoder)
import Std:Result (Ok, Err)

type Card = { id : Int }

isCard text =
    match decodeString decoder text
        when Ok _ ->
            true
        when Err _ ->
            false

export
main _ = 0
