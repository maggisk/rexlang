-- 64 bits on both targets, also where JavaScript's own operators only have 32.
-- expect:
--   8 14 6 -13
--   40 5
--   4294967296 1099511627776 4503599627370496
--   4294967295 0 -1 -4294967296
--   4294967297 -2 -4294967296 0
--   4294967296 -1099511627776 5 -5
--   8589934592 -1 0 -8589934592
--   0 0 0 0
--   0 -1 0 -1

import Std:IO (println)
import Std:Bitwise (bitAnd, bitOr, bitXor, bitNot, shiftLeft, shiftRight)

export
main _ =
    let
        _ = println "${bitAnd 12 10} ${bitOr 12 10} ${bitXor 12 10} ${bitNot 12}"
        _ = println "${shiftLeft 5 3} ${shiftRight 40 3}"
        _ = println "${shiftLeft 1 32} ${shiftLeft 1 40} ${shiftLeft 1 52}"
        _ = println "${bitAnd (-1) 0xFFFFFFFF} ${bitAnd 0xFFFFFFFF 0x100000000} ${bitOr (-1) 0xFFFFFFFF} ${bitXor (-1) 0xFFFFFFFF}"
        _ = println "${bitAnd 0x1FFFFFFFF (-0xFFFFFFFF)} ${bitNot 1} ${bitNot 0xFFFFFFFF} ${bitNot (-1)}"
        _ = println "${shiftRight (shiftLeft 1 40) 8} ${shiftLeft (-1) 40} ${shiftRight 0x500000000 32} ${shiftRight (-0x500000000) 32}"
        _ = println "${bitXor 0x100000000 0x300000000} ${shiftRight (-1) 63} ${shiftRight 1 63} ${bitAnd (-0x100000001) (-0x200000000)}"
        _ = println "${shiftLeft 1 64} ${shiftLeft 1 (-1)} ${shiftLeft (-1) 100} ${shiftLeft 2 63}"
        _ = println "${shiftRight 1 64} ${shiftRight (-1) 64} ${shiftRight 5 (-1)} ${shiftRight (-5) (-1)}"
    in 0
