-- A constant can use one impl, and another impl that constant.
-- expect:
--   p-foo p-foo

import Std:IO (println)

type Foo = Foo

type Bar = Bar

a = show Foo

impl Show Bar where
    show _ = a

impl Show Foo where
    show _ = prefix ++ "foo"

prefix = "p" ++ "-"

export
main _ =
    let _ = println "${a} ${show Bar}"
    in 0
