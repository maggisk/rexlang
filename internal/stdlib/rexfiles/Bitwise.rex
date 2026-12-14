-- Std:Bitwise — bitwise operations on integers
--
-- All of them compute with 64 bits, also in JavaScript. There the result is the nearest number that JavaScript has, so it is exact as long as
-- all numbers are between -2^53 and 2^53.

export external bitAnd : Int -> Int -> Int

test "bitAnd" =
    assert bitAnd 0xFF 0x0F == 0x0F
    assert bitAnd 0b1100 0b1010 == 0b1000


export external bitOr : Int -> Int -> Int

test "bitOr" =
    assert bitOr 0xFF 0x0F == 0xFF
    assert bitOr 0b1100 0b1010 == 0b1110


export external bitXor : Int -> Int -> Int

test "bitXor" =
    assert bitXor 0xFF 0x0F == 0xF0
    assert bitXor 0b1100 0b1010 == 0b0110


export external bitNot : Int -> Int

test "bitNot" =
    -- bitNot inverts all bits; bitAnd to mask to 8 bits for readability
    assert bitAnd (bitNot 0x0F) 0xFF == 0xF0


-- | Move all bits to the left by a number of places. Below 0 and above 63 nothing is left: shiftLeft 1 64 is 0.
export external shiftLeft : Int -> Int -> Int

test "shiftLeft" =
    assert shiftLeft 1 4 == 16
    assert shiftLeft 0b0001 3 == 0b1000


-- | Move all bits to the right, and keep the sign: shiftRight (-8) 1 is -4. With a number below 0 or above 63 only the sign is left,
-- so the result is 0 or -1.
export external shiftRight : Int -> Int -> Int

test "shiftRight" =
    assert shiftRight 16 4 == 1
    assert shiftRight 0b1000 3 == 0b0001
