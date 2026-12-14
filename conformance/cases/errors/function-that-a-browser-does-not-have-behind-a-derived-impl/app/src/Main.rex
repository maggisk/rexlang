-- If the way goes through an impl that nobody wrote, the error shows the code that leads to it and not the type.
-- expect native:
--   [Both ? 1]
-- rejects browser:
--   Std:Env.getEnvOr is not available on the browser target
--   main → show for Both → lib:Config.show for Home → Std:Env.getEnvOr
--   src/Main.rex
-- shows:
--   let _ = println [Both home 1]
-- differs: step 3d of the plan, what a target does not have is a compile error

import Std:IO (println)
import lib:Config (Home, home)

type Both = Both Home Int | Neither

export
main _ =
    let _ = println [Both home 1]
    in 0
