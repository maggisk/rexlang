-- With a signature, a constant can work for every type that has an impl. Each use
-- has its own type.
-- expect:
--   1 ok
--   [1, 2] []
--   10

import Std:IO (println)

after text shower = \x -> text ++ " " ++ shower x

one : Show b => b -> String
one = after "1" show

type Named a = { value : a, text : a -> String }

shown : Show a => a -> Named a
shown x = Named { value = x, text = show }

texts : Show a => [a -> String]
texts = [show, \x -> show [x]]

describe named =
    let text = named.text
    in text named.value

first fs x =
    match fs
        when [f|_] ->
            f x
        when [] ->
            ""

export
main _ =
    let
        _ = println (one "ok")
        _ = println "${describe (shown [1, 2])} ${first texts []}"
        _ = println (first texts 10)
    in 0
