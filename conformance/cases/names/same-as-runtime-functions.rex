-- These are ordinary names for a user, though the generated Go and JavaScript
-- have functions of their own that are called something like it.
-- expect:
--   a-b 6 11 12 13

import Std:IO (println)

join a b = a ++ "-" ++ b

repeat n = n * 3

display n = n + 10

call n = n + 10

apply n = n + 10

export
main _ =
    let _ = println "${join "a" "b"} ${repeat 2} ${display 1} ${call 2} ${apply 3}"
    in 0
