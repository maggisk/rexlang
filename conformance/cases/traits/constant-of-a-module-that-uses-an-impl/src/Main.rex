-- The constant of a module uses an impl of the trait, and an impl of this module
-- uses that constant.
-- expect:
--   1x

import Std:IO (println)
import Label (label)

type Foo = Foo

prefix = label ++ "x"

impl Show Foo where
    show _ = prefix

export
main _ =
    let _ = println (show Foo)
    in 0
