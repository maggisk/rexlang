-- Several equations for one function do not exist, so a parameter has to match every value.
-- rejects:
--   the parameter (Just n) does not match every value, for example not Nothing. Give it a name, and use 'match' in the function to say what happens then
-- shows:
--   when_ (Just n) = n

import Std:Maybe (Just)

when_ (Just n) = n

export
main _ = 0
