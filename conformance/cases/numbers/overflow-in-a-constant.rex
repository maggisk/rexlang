-- Int arithmetic wraps around at 64 bits, also when the compiler can work out
-- the result.
-- differs: an Int is exact up to 2^53 in JavaScript (docs/revival-plan.md, section 3)
-- expect native:
--   -9223372036854775808
-- expect browser:
--   9223372036854776000

import Std:IO (println)

export
main _ =
    let _ = println "${9223372036854775807 + 1}"
    in 0
