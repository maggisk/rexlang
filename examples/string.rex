-- String module examples

import Std:String (toUpper, split, join, length)

test "split and join" =
    assert ("hello world rex" |> split " " |> join "-" == "hello-world-rex")

test "characters by number" =
    assert ("caf\u{e9}" == "café")
    assert (length "\u{1f600}" == 1)
    assert ("\u{24}{no interpolation}" == "\${no interpolation}")

test "toUpper" =
    assert (toUpper "hello" == "HELLO")
