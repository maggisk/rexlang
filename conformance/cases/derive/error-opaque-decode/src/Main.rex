-- rejects:
--   Team cannot be decoded here, because it contains Email: Team -> people -> email -> Email. Email is opaque — its derived decoder would bypass the module's smart constructors. Define `impl Decode Email` in module Email to allow decoding.
-- shows:
--   Team:decode ""

import Email (Person, works)

type Team = { people : [Person], lead : Int }

team = Team:decode ""

export
main _ = 0
