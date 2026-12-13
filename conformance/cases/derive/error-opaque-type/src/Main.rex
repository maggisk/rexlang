-- What is in an opaque type of another module is not shown in the error either.
-- rejects:
--   App has no Eq, because its field open contains a function: App -> Open -> Conf. Write an impl of Eq for Conf in Secret, or compare something else
-- shows:
--   app == app

import Secret (Open, open)

type App = { name : String, open : Open }

app = App "a" (open ())

same = app == app

export
main _ = 0
