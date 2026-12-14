-- The way to such a function can go through an impl that the program passes to a general function.
-- expect native:
--   [none]!
-- rejects browser:
--   Std:Env.getEnvOr is not available on the browser target
--   main → show for Home → Std:Env.getEnvOr
-- shows:
--   show _ = getEnvOr "REX_IS_NEVER_SET" "none"
-- differs: step 3d of the plan, what a target does not have is a compile error

import Std:IO (println)
import Std:Env (getEnvOr)

type Home = Home

impl Show Home where
    show _ = getEnvOr "REX_IS_NEVER_SET" "none"

loud : Show a => a -> String
loud x =
    "${x}!"

export
main _ =
    let _ = println (loud [Home])
    in 0
