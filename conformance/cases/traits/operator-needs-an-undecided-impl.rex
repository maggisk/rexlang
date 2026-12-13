-- The impl of Eq for Opt needs a value of the type in it, and nothing says which type that is. Here it is
-- in another type, which has a derived impl.
-- rejects:
--   cannot tell which impl of Default (==) needs here: it compares values of type Wrap _, and nothing says what _ is
-- shows:
--   if Wrap None == Wrap None then

import Std:IO (println)

trait Default a where
    default : a

impl Default Int where
    default = 0

type Wrap a = Wrap (Opt a)

type Opt a = None | Some a

getOr x =
    match x
        when None ->
            default
        when Some v ->
            v

impl Eq (Opt a) where
    eq x y = getOr x == getOr y

export
main _ =
    let _ = println (if Wrap None == Wrap None then "same" else "other")
    in 0
