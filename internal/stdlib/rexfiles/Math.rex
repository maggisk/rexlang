-- # Numbers
--
-- An Int has 64 bits in a native program. In JavaScript it is a plain number, which is exact from -2^53 to 2^53 (9007199254740992).
-- Beyond that it becomes the nearest number that JavaScript has, so a result can differ from the native one. A Float has 64 bits
-- everywhere, and + - * / and sqrt give the same on both targets.


-- # Builtins

export external toFloat : Int -> Float

-- | Make a number of any type from an Int, so that a function for all numbers can use
--   constants: fromInt 0 is 0 or 0.0. There is no host code for this one. The compiler knows
--   how each type of number does it.
export external fromInt : Num a => Int -> a

-- | The nearest Int. Halves go away from zero: round 2.5 is 3, and round (-2.5) is -3.
--
--   For all four of these, NaN gives 0, and what is too large for an Int gives the largest or the smallest one (2^63 - 1 and -2^63. In
--   JavaScript the first one is 2^63).
export external round : Float -> Int

test "round" =
    assert (round 2.5 == 3)
    assert (round (-2.5) == -3)
    assert (round 0.49999999999999994 == 0)
    assert (round (0.0 / 0.0) == 0)

-- | The largest Int that is not above the number: floor (-2.5) is -3.
export external floor : Float -> Int

-- | The smallest Int that is not below the number: ceiling (-2.5) is -2.
export external ceiling : Float -> Int

-- | The number without what comes after the decimal point: truncate (-2.5) is -2.
export external truncate : Float -> Int

export external sqrt : Float -> Float

-- The functions from here on come from the host. Their last digits can differ between the two targets, and from one processor or browser
-- to the next. So compare their results with some tolerance, and do not use them to make a key.

-- | pow 2.0 10.0 is 1024.0.
export external pow : Float -> Float -> Float

export external sin : Float -> Float

export external cos : Float -> Float

export external tan : Float -> Float

export external asin : Float -> Float

export external acos : Float -> Float

export external atan : Float -> Float

export external atan2 : Float -> Float -> Float

export external log : Float -> Float

export external exp : Float -> Float

-- These two are the same everywhere.

export external pi : Float

export external e : Float


-- # Derived


-- | A number without its sign.
--
--     abs (-2) == 2
--
export
abs : (Num a, Ord a) => a -> a
abs x =
    if x > fromInt 0 then
        x
    else
        fromInt 0 - x

test "abs" =
    assert (abs (-2) == 2)
    assert (abs 2.5 == 2.5)


-- | The smaller of two numbers.
--
--     min 1 2 == 1
--
export
min : (Num a, Ord a) => a -> a -> a
min x y =
    if y < x then
        y
    else
        x

test "min" =
    assert (min 1 2 == 1)
    assert (min 2.5 1.5 == 1.5)


-- | The larger of two numbers.
--
--     max 1 2 == 2
--
export
max : (Num a, Ord a) => a -> a -> a
max x y =
    if y > x then
        y
    else
        x

test "max" =
    assert (max 1 2 == 2)
    assert (max 2.5 1.5 == 2.5)


-- | Restrict a value to a given range.
--
--     clamp 0 10 15 == 10
--     clamp 0 10 -3 == 0
--
export
clamp : (Num a, Ord a) => a -> a -> a -> a
clamp lo hi x =
    max lo (min hi x)


-- | Convert radians to degrees.
--
--     degrees pi == 180.0
--
export
degrees : Float -> Float
degrees r =
    r * (180.0 / pi)


-- | Convert degrees to radians.
--
--     radians 180.0 == 3.141592653589793
--
export
radians : Float -> Float
radians d =
    d * (pi / 180.0)


-- | Logarithm with a given base. It is made of log, so the last digits can differ too.
--
--     logBase 10.0 100.0 == 2.0
--
export
logBase : Float -> Float -> Float
logBase base x =
    log x / log base
