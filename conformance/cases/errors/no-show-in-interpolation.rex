-- rejects:
--   no Show instance for type Int -> Int, because functions cannot be shown
-- shows:
--   second ${next}

import Std:IO (println)

next : Int -> Int
next n = n + 1

text n = """
    first ${n}
    second ${next}
    """

export
main _ =
    let _ = println (text 1)
    in 0
