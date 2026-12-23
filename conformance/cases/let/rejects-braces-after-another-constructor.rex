-- rejects:
--   Just is not a record type, so it cannot be written with braces
-- shows:
--   Just { value = x } = m

import Std:Maybe (Just)

f m =
    let
        Just { value = x } = m
    in x

main _ = 0
