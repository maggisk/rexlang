-- rejects:
--   'doubel' is not exported by module 'Numbers'
--   Did you mean 'double'?

import Numbers (doubel)

export
main _ =
    doubel 0
