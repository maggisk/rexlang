-- Float arithmetic

import Std:Math (sqrt, toFloat)


pi = 3.14159
circleArea r = pi * r * r
hypotenuse a b = (toFloat a * toFloat a + toFloat b * toFloat b) |> sqrt

test "circle area" =
    assert (circleArea 1.0 == 3.14159)

test "hypotenuse" =
    assert (hypotenuse 3 4 == 5.0)


-- A function that only does arithmetic works for Int and Float
square x = x * x

-- The annotation says the same
average : Float -> Float -> Float
average a b = (a + b) / 2.0

distance : Num a => a -> a -> a
distance a b = square (a - b)

test "arithmetic on any number" =
    assert (square 3 == 9)
    assert (square 1.5 == 2.25)
    assert (distance 2 5 == 9)
    assert (distance 2.0 2.5 == 0.25)
    assert (average 1.0 2.0 == 1.5)
    assert (-(square 0.5) == -0.25)
