-- A line that works out something for nobody.
-- rejects:
--   this line gives Int, and nothing looks at it. A line without a name has to give (). Give it a name with x = ..., or ignore it with _ = ...
-- shows:
--   1 + 1

export
main _ =
    let
        1 + 1
    in 0
