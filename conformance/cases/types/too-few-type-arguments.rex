-- rejects:
--   argument
--   Maybe

import Std:Maybe (Maybe, Just, Nothing)

f : Maybe -> Int
f _ = 1

export
main _ =
    0
