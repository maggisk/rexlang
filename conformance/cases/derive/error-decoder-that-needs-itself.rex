-- A decoder has no argument, so one that uses itself outside of a function would never be complete.
-- rejects:
--   in impl Decode Folder, 'decoder' takes no argument, so it is worked out where it is used, and that needs it again, so it would never end
--   write succeed () |> andThen (\_ -> decoder)
-- shows:
--   decoder = map2 Folder (field "name" string) (field "folders" (list decoder))

import Std:Json.Decode (Decode, decoder, field, list, map2, string)

type Folder = { name : String, folders : [Folder] }

impl Decode Folder where
    decoder = map2 Folder (field "name" string) (field "folders" (list decoder))

export
main _ = 0
