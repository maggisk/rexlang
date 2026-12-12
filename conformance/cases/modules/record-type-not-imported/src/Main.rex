-- Only update is imported, so Model is an unknown name here.
-- rejects:
--   Model

import Pages.A (update)

make n = Model { count = n }

export
main _ =
    0
