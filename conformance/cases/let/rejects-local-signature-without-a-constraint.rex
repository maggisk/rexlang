-- rejects:
--   the body of 'text' needs Show a, but its signature does not say so. Change the signature to:
--   text : Show a => a -> String
-- shows:
--   text : a -> String

f _ =
    let
        text : a -> String
        text y = show y
    in text 1

export
main _ = 0
