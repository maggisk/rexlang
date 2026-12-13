-- rejects:
--   cannot tell which impl of Default ${...} needs here: it shows a value of type Opt _, and nothing says what _ is
-- shows:
--   println "${opt 1}"

import Std:IO (println)

trait Default a where
    default : a

impl Default Int where
    default = 0

type Opt a = None | Some a

getOr x =
    match x
        when None ->
            default
        when Some v ->
            v

impl Show (Opt a) where
    show x = show (getOr x)

opt _ = None

export
main _ =
    let _ = println "${opt 1}"
    in 0
