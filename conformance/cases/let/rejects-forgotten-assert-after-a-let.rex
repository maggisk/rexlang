-- The line of the test starts with let, and that is where the error is.
-- rejects:
--   this line gives a Bool, and nothing looks at it. Write 'assert' before it to check that it is true, or ignore it with let _ = ...
-- shows:
--       let

main _ = 0

test "forgotten" =
    assert true
    let
        x = 1
        y = 2
    in x == y
