-- A constructor is shown with its whole name.
-- expect:
--   Foo_Bar Baz_ 1 A__B

import Std:IO (println)

type T = Foo_Bar | Baz_ Int

type U = A__B

export
main _ =
    let _ = println "${Foo_Bar} ${Baz_ 1} ${A__B}"
    in 0
