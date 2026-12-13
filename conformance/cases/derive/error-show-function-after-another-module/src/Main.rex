-- A shows a type with a function in it, so its derived impl shows the function. B must not
-- be able to do that because of it.
-- rejects:
--   no Show instance for type Int -> Int, because functions cannot be shown
-- shows:
--   b = show (\x -> x + 1)

import Std:IO (println)
import A (a)
import B (b)

export
main _ =
    let _ = println (a ++ b)
    in 0
