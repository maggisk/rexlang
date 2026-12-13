-- Impls and equality belong to one of the two types.
-- expect:
--   app text, lib <b>
--   app small, lib small
--   true

import Std:IO (println)
import Html (Html, Text, Size, Small)
import lib:Html as L

export
main _ =
    let
        _ = println "${show (Text "text")}, ${show (L.Text "b")}"
        _ = println "${show Small}, ${show L.Small}"
        _ = println "${L.Text "a" == L.Text "a"}"
    in 0
