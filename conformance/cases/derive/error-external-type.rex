-- rejects:
--   Room has no Eq, because the argument of its constructor Open contains a value of the external type Pid
--   Write an impl of Eq for Room, or compare something else
-- shows:
--   eq a b

import Std:Process (Pid)

type Room = Closed | Open [Pid Int]

same : Room -> Room -> Bool
same a b = eq a b

export
main _ = 0
