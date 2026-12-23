-- Each target needs its own definition only, whether or not the program uses the name. The browser's is missing.
-- differs: each target has its own file
-- expect native:
--   1
-- rejects browser:
--   Host.browser.rex does not define 'place', which src/Host.rex declares for every platform. Write it there:
--       place _ =
--           todo "place"

import Std:IO (println)
import Host (size)

export
main _ =
    let println "${size}"
    in 0
