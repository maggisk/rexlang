-- rejects:
--   \u{d83d} is no character, because d800 to dfff are only halves of one in UTF-16 at line 4, col 9

text = "\u{d83d}\u{de00}"

main _ = 0
