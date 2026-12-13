-- rejects:
--   no Eq instance for type Pid Int, because its values come from the host language and cannot be compared
-- shows:
--   eq a b

import Std:Process (Pid)

same : Pid Int -> Pid Int -> Bool
same a b = eq a b

export
main _ = 0
