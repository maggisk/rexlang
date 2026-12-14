-- A field can be called like something that every object of JavaScript has.
-- expect:
--   Object { toJSON = 1, __proto__ = 2, constructor = x }
--   false true
--   Object { toJSON = 1, __proto__ = 3, constructor = y }
--   3 5 6
--   Outer { __proto__ = Object { toJSON = 1, __proto__ = 7, constructor = x }, rest = 0 }
--   Outer { __proto__ = Object { toJSON = 1, __proto__ = 2, constructor = x }, rest = 0 }
--   Map [(__proto__, 1), (constructor, 2)] Just 1

import Std:IO (println)
import Std:Map as Map

type Object = { toJSON : Int, __proto__ : Int, constructor : String }

type Outer = { __proto__ : Object, rest : Int }

read o =
    match o
        when Object { __proto__ = n } ->
            n

export
main _ =
    let
        o = Object { toJSON = 1, __proto__ = 2, constructor = "x" }
        changed = { o | __proto__ = 3, constructor = "y" }
        _ = println o
        _ = println "${o == changed} ${o == { changed | __proto__ = 2, constructor = "x" }}"
        _ = println changed
        _ = println "${changed.__proto__} ${read (Object 1 5 "z")} ${read { o | __proto__ = o.__proto__ * 3 }}"
        outer = Outer { __proto__ = o, rest = 0 }
        _ = println { outer | __proto__.__proto__ = 7 }
        _ = println outer
        names = Map.fromList [("constructor", 2), ("__proto__", 1)]
        _ = println "${names} ${Map.lookup "__proto__" names}"
    in 0
