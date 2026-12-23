-- rejects:
--   a signature has a line of its own, right above the definition: both go below the 'let'
-- shows:
--   let x : Int = 1

f _ =
    let x : Int = 1
    in x

export
main _ = 0
