-- rejects:
--   an impl of Decode for Card can only be in Card, the module of the type. The derived impl could already be in use there, and a program must not decode a type in two ways
-- shows:
--   impl Decode Card where

import Std:Json.Decode (Decode, succeed)
import Card (Card)

impl Decode Card where
    decoder = succeed (Card 1)

export
main _ = 0
