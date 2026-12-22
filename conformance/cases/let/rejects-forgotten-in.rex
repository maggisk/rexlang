-- Without in, the last line would be one of the let.
-- rejects:
--   there should be an 'in' before this, or it is a line of the let above and has to start in the same column as the others
-- shows:
--   a + 1

import Std:IO (println)

export
main _ =
    let
        println "a"
        a = 1
    a + 1
