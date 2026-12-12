-- expect:
--   a "quoted" \ line
--   next	tab
--   $5 {x}
--   two
--     lines "here" 3
--   inner x1
--   true true false

import Std:IO (println)

export
main _ =
    let
        _ = println "a \"quoted\" \\ line\nnext\ttab"
        _ = println "\$5 {x}"
        _ = println """
two
  lines "here" ${1 + 2}"""
        wrap = \s -> "inner ${s}"
        _ = println "${wrap "x${1}"}"
        _ = println "${"a" < "b"} ${"a" == "a"} ${"b" <= "a"}"
    in 0
