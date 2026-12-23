-- One file alone cannot have declarations.
-- differs: each target has its own file
-- rejects native:
--   there is no file main.native.rex to define 'size', which main.rex declares for every platform
-- rejects browser:
--   there is no file main.browser.rex to define 'size', which main.rex declares for every platform

platform size : Int

export
main _ = 0
