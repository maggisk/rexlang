-- rejects:
--   a pattern needs parentheses to be a parameter: (Card { title = t })
-- shows:
--   title Card { title = t } = t

type Card = { title : String }

title Card { title = t } = t

export
main _ = 0
