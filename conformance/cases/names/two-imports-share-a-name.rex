-- rejects:
--   'length'
--   Std:List
--   Std:String
--   String.length

import Std:List (length)
import Std:String (length)

export
main _ =
    length "abc"
