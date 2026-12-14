-- JavaScript has only the Ints up to 2^53, and a wrong number would be worse than none.
-- expect native:
--   Just 9007199254740993 Just -9007199254740993 Just 9223372036854775807
-- expect browser:
--   Nothing Nothing Nothing
-- differs: an Int is exact up to 2^53 in JavaScript (docs/revival-plan.md, section 6)

import Std:IO (println)
import Std:String (parseInt)

export
main _ =
    let _ = println "${parseInt "9007199254740993"} ${parseInt "-9007199254740993"} ${parseInt "9223372036854775807"}"
    in 0
