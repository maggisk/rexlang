-- Nobody but the library can write an impl.
-- rejects:
--   Stream Int has no Eq, because argument 2 of its constructor Cons is a function. Compare something else
-- shows:
--   eq

import Std:Stream as S

same = eq (S.fromList [1]) (S.fromList [1])

export
main _ = 0
