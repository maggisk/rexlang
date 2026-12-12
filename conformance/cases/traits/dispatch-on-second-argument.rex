-- The impl follows from the type, wherever it appears in the signature.
-- expect:
--   > x
--   > 5

import Std:IO (println)

trait Render a where
    render : String -> a -> String

type Html = Html String

impl Render Html where
    render prefix h =
        match h
            when Html s ->
                prefix ++ s

impl Render Int where
    render prefix n = prefix ++ showInt n

export
main _ =
    let
        _ = println (render "> " (Html "x"))
        _ = println (render "> " 5)
    in 0
