-- A method is a function, however the impl gets it.
-- expect:
--   foo
--   foo
--   bar 3

import Std:IO (println)

type Foo = Foo

type Bar = Bar Int

showFoo _ = "foo"

impl Show Foo where
    show = showFoo

prefixed prefix b =
    match b
        when Bar n ->
            "${prefix} ${n}"

impl Show Bar where
    show = prefixed "bar"

export
main _ =
    let
        _ = println (show Foo)
        _ = println (Foo:show Foo)
        _ = println (show (Bar 3))
    in 0
