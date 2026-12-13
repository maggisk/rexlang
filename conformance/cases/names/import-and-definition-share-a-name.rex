-- rejects:
--   'length' is imported from Std:List
--   another name

import Std:List (length)

length = 3

export
main _ =
    length
