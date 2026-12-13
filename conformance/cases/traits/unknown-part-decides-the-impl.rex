-- decode returns the type, so the impl for lists cannot do without one for what is in
-- the list, and nothing says what that is.
-- rejects:
--   cannot tell which impl of Codec 'encode' needs here: its type is [_] -> String
--       encodeInt : [Int] -> String
--       encodeInt = encode

import Std:IO (println)
import Std:List (map)

trait Codec a where
    encode : a -> String
    decode : String -> a

impl Codec Int where
    encode n = showInt n
    decode _ = 0

impl Codec [a] where
    encode xs = xs |> map encode |> show
    decode _ = []

export
main _ =
    let _ = println (encode [])
    in 0
