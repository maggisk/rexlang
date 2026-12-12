-- A browser has no environment variables, so none is ever set there.
-- expect:
--   Nothing fallback

import Std:IO (println)
import Std:Env (getEnv, getEnvOr)

export
main _ =
    let _ = println "${getEnv "REX_IS_NEVER_SET"} ${getEnvOr "REX_IS_NEVER_SET" "fallback"}"
    in 0
