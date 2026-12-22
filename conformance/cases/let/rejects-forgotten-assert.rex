-- In a test, a comparison without assert would check nothing.
-- rejects:
--   this line gives a Bool, and nothing looks at it. Write 'assert' before it to check that it is true, or ignore it with let _ = ...
-- shows:
--   x == 3

main _ = 0

test "forgotten" =
    let x = 1
    x == 3
    assert true
