-- rejects:
--   Email
--   opaque
-- shows:
--   user (E.Email text) = text

import Email as E

user (E.Email text) = text

export
main _ = 0
