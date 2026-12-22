-- rejects:
--   [a] already has an impl of Encode, as all built-in types do, so there cannot be another one

import Std:Json (Encode, encode)

impl Encode (List a) where
    encode xs =
        encode 1

export
main _ = 0
