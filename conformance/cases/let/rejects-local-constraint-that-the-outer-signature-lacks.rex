-- rejects:
--   the signature asks for Show a, but a is the same type as in the signature of 'f', which does not say so. Change the signature to:
--   f : Show a => a -> String
-- shows:
--   text : Show a => a -> String

f : a -> String
f x =
    let
        text : Show a => a -> String
        text y = show y
    in text x

export
main _ = 0
