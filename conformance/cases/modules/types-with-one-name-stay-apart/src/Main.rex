-- B's message is not a message for A, though both types are called Msg.
-- rejects:
--   A.Msg
--   B.Msg

import Pages.A as A
import Pages.B as B

export
main _ =
    let model = A.update B.Other A.init
    in 0
