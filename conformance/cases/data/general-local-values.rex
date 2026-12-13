-- A local definition can be general, also if it takes several steps to work it out, and
-- if it needs an impl for each use.
-- expect:
--   1 a
--   <1> <a>
--   ([[1], [], []], [[a], [], []])

import Std:IO (println)
import Std:Maybe (Maybe, Just, Nothing)

around left right text = left ++ text ++ right

wrap sides x =
    match sides
        when Just (left, right) ->
            around left right (say x)
        when Nothing ->
            say x

trait Say a where
    say : a -> String

impl Say Int where
    say n = showInt n

impl Say String where
    say s = s

export
main _ =
    let
        plain = wrap Nothing
        marked = wrap (Just ("<", ">"))
        lists = [[], []]
        unused = wrap (Just ("", ""))
        _ = println (plain 1 ++ " " ++ plain "a")
        _ = println (marked 1 ++ " " ++ marked "a")
        _ = println (show ([1] :: lists, ["a"] :: lists))
    in 0
