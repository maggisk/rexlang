-- Importing a function does not import the types that it mentions. The error says
-- what to write.
-- rejects:
--   unknown type 'Model'
--   import Pages.A (Model, init)

import Pages.A (init)

count : Model -> Int
count model = model.count

export
main _ =
    count init
