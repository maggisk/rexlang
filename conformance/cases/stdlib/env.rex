-- A native program sees its environment. A page has none.
-- expect native:
--   Nothing fallback
-- rejects browser:
--   Std:Env.getEnv is not available on the browser target
-- differs: step 3d of the plan, what a target does not have is a compile error

import Std:IO (println)
import Std:Env (getEnv, getEnvOr)

export
main _ =
    let _ = println "${getEnv "REX_IS_NEVER_SET"} ${getEnvOr "REX_IS_NEVER_SET" "fallback"}"
    in 0
