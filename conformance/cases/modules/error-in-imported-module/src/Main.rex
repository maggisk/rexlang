-- rejects:
--   Int
--   String

import Broken (label)

export
main _ =
    let _ = label 3
    in 0
