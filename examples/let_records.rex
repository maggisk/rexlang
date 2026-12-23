-- Taking a record apart in a let. Other patterns stand in parentheses: let (a, b) = pair

import Std:Maybe (Just, Maybe, Nothing)

type Size = { width : Int, height : Int }
type Shape = { name : String, size : Size }

square =
    Shape { name = "square", size = Size { width = 3, height = 3 } }

area shape =
    let
        Shape { size = Size { width = w, height = h } } = shape
    in w * h

-- With <-, for what is in a Just or an Ok
widthOf : Maybe Size -> Maybe Int
widthOf size =
    let
        Size { width = w } <- size
    in Just w

test "in a let" =
    assert (area square == 9)

test "with an arrow" =
    assert (widthOf (Just square.size) == Just 3)
    assert (widthOf Nothing == Nothing)

test "in a test" =
    let Shape { name = n } = square
    assert (n == "square")
