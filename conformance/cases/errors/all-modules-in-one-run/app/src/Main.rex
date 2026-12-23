-- Modules that do not import each other are all checked. Main imports both, so nothing is said about it.
-- rejects:
--   src/Left.rex:3:8
--   src/Right.rex:3:13
-- marks:
--   "left"
--   "right"

import Left (left)
import Right (right)

main _ =
    left ++ right
