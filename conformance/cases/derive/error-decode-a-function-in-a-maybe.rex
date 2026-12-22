-- rejects:
--   App has no Decode, because its field config contains a function: App -> Config -> onClick. Write an impl of Decode for Config, or decode something else
-- shows:
--   App:decode "{}"

import Std:Maybe (Maybe)

type Config = { onClick : Maybe (Int -> Int) }

type App = { config : [Config] }

app = App:decode "{}"

export
main _ = 0
