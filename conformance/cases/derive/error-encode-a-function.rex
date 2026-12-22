-- rejects:
--   Config has no Encode, because its field onClick is a function. Write an impl of Encode for Config, or encode something else
-- shows:
--   encodeString config

import Std:Json (encodeString)

type Config = { name : String, onClick : Int -> Int }

config = Config { name = "x", onClick = \n -> n }

export
main _ =
    let _ = encodeString config
    in 0
