-- expect:
--   8 14 6 -13
--   40 5
--   4294967296

import Std:IO (println)
import Std:Bitwise (bitAnd, bitOr, bitXor, bitNot, shiftLeft, shiftRight)

export
main _ =
    let
        _ = println "${bitAnd 12 10} ${bitOr 12 10} ${bitXor 12 10} ${bitNot 12}"
        _ = println "${shiftLeft 5 3} ${shiftRight 40 3}"
        _ = println "${shiftLeft 1 32}"
    in 0
