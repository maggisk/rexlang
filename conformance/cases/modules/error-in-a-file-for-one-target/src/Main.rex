-- The error names the file and the line that it is in, though both files make up
-- one module.
-- differs: each target has its own file
-- rejects native:
--   Where.native.rex
--   Int
-- rejects browser:
--   Where.browser.rex
--   Bool
-- shows:
--   place = label

import Where (place)

export
main _ =
    let _ = place
    in 0
