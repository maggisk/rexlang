-- The impl opens the log when it knows the name, before logTo has all arguments. So log
-- is worked out once and has one type, as if it was a call of any function.
-- expect:
--   open a.log
--   a.log: 1
--   a.log: 2

import Std:IO (println)

trait Log a where
    logTo : String -> a -> ()

impl Log Int where
    logTo name =
        let _ = println ("open " ++ name)
        in \n ->
            let _ = println (name ++ ": " ++ showInt n)
            in ()

impl Log String where
    logTo name text =
        let _ = println (name ++ ": " ++ text)
        in ()

log = logTo "a.log"

export
main _ =
    let
        _ = log 1
        _ = log 2
    in 0
