-- rejects:
--   Email

import Email (Email, text)

export
main _ =
    let _ = text (Email "not checked")
    in 0
