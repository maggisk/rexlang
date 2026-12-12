-- rejects:
--   does not match every value
--   Nothing
--   'match'

import Std:Maybe (Just, Nothing)

first x =
    let (Just y) = x
    in y

export
main _ =
    first (Just 0)
