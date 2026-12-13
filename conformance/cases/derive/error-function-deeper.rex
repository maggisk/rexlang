-- The error shows the shortest way to what cannot be compared.
-- rejects:
--   App has no Ord, because its field parts contains a function: App -> Part -> Config -> onClick
-- shows:
--   compare app app

import Std:IO (println)

-- Through this one it would be longer
type App = { parent : Parent, parts : [Part] }

type Parent = None | Parent App

type Part = Part Int Config

type Config = { onClick : Int -> Int }

export
main _ =
    let
        app = App { parent = None, parts = [] }
        _ = println (show (compare app app))
    in 0
