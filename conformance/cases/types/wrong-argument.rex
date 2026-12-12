-- rejects:
--   String
--   Int

shout : String -> String
shout s = s ++ "!"

export
main _ =
    let _ = shout 1
    in 0
