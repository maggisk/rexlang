-- The name of a type and that of a constructor, put together, can be the name of
-- another type.
-- expect:
--   circle 3
--   bc c
--   Foo_Bar Baz_ 1 B_C
--   true false

import Std:IO (println)

type Shape = Circle | Square

type Shape_Circle = { r : Int }

type A = B_C

type A_B = C

type Long = Foo_Bar | Baz_ Int

name s =
    match s
        when Circle ->
            "circle"
        when Square ->
            "square"

ofA a =
    match a
        when B_C ->
            "bc"

ofAB a =
    match a
        when C ->
            "c"

export
main _ =
    let
        c = Shape_Circle { r = 3 }
        _ = println "${name Circle} ${c.r}"
        _ = println "${ofA B_C} ${ofAB C}"
        _ = println "${Foo_Bar} ${Baz_ 1} ${B_C}"
        _ = println "${Foo_Bar == Foo_Bar} ${Foo_Bar == Baz_ 1}"
    in 0
