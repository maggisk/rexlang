-- What a package needs is shown at the place in the program that leads there. The way can go through an impl.
-- expect native:
--   home ? port 80
-- rejects browser:
--   Std:Env.getEnvOr is not available on the browser target
--   main → describe → lib:Config.show for Home → lib:Config.read → Std:Env.getEnvOr
-- shows:
--   describe x = "home ${x} port ${port}"
-- differs: step 3d of the plan, what a target does not have is a compile error

import Std:IO (println)
import lib:Config (Home, home, port)

describe : Home -> String
describe x = "home ${x} port ${port}"

export
main _ =
    let _ = println (describe home)
    in 0
