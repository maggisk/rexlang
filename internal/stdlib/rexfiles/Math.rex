-- # Builtins

export external toFloat : Int -> Float

-- | Make a number of any type from an Int, so that a function for all numbers can use
--   constants: fromInt 0 is 0 or 0.0. There is no host code for this one. The compiler knows
--   how each type of number does it.
export external fromInt : Num a => Int -> a

export external round : Float -> Int

export external floor : Float -> Int

export external ceiling : Float -> Int

export external truncate : Float -> Int

export external sqrt : Float -> Float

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


-- | Logarithm with a given base.
--
--     logBase 10.0 100.0 == 2.0
--
export
logBase : Float -> Float -> Float
logBase base x =
    log x / log base
