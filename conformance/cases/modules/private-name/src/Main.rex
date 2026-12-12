-- rejects:
--   not exported
--   secret

import Vault (secret)

export
main _ =
    secret
