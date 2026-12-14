-- A program for a browser can import a module that also has functions for native programs only, as long as
-- it cannot reach them.
-- expect:
--   /about
--   3

import Std:IO (println, readFile)
import Std:Http.Server (serve, ok, Request)
import lib:Files (load, about)

start _ = serve 8080 (\req -> ok (load req.path))

count text =
    let fromFile name = readFile name
    in 3

export
main _ =
    let
        _ = println about
        _ = println (count about)
    in 0
