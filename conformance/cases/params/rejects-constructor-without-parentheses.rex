-- rejects:
--   a pattern needs parentheses to be a parameter: (Nothing)
-- shows:
--   size Nothing = 0

import Std:Maybe (Just, Nothing)

size Nothing = 0

export
main _ = 0
