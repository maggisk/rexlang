-- rejects:
--   'b' stands twice in the parameters of this function. Give each its own name, or write _ for what is not needed
-- shows:
--   \(a, b) (b, _) -> a

f = \(a, b) (b, _) -> a

export
main _ = 0
