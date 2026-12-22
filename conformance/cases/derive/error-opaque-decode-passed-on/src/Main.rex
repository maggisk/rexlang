-- It counts who chooses the type, also if somebody else uses the decoder.
-- rejects:
--   Email is opaque — its derived decoder would bypass the module's smart constructors. Define `impl Decode Email` in module Email to allow decoding.
-- shows:
--   emails text = Load.all text

import Std:Json.Decode (DecodeError)
import Std:Result (Result)
import Email (Email)
import Load as Load

emails : String -> Result [(Int, Email)] DecodeError
emails text = Load.all text

export
main _ = 0
