-- Negative numbers in patterns

import Std:Maybe (Just, Maybe, Nothing)

sign n =
    match n
        when -1 ->
            "minus one"
        when 0 ->
            "zero"
        when _ ->
            "something else"

-- In a tuple, a list or a field, there are no parentheses
move step =
    match step
        when (-1, 0) ->
            "left"
        when (1, 0) ->
            "right"
        when _ ->
            "elsewhere"

-- As the argument of a constructor, a negative number needs them, as in an expression
change x =
    match x
        when Just (-0.5) ->
            "half as much"
        when Just _ ->
            "changed"
        when Nothing ->
            "the same"

test "Int" =
    assert (sign (-1) == "minus one")
    assert (sign 1 == "something else")

test "in a tuple" =
    assert (move (-1, 0) == "left")

test "as an argument" =
    assert (change (Just (-0.5)) == "half as much")
    assert (change Nothing == "the same")
