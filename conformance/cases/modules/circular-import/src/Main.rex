-- rejects:
--   circular import

import Ping (ping)

export
main _ =
    ping 3
