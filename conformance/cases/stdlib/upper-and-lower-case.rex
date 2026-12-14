-- Each code point becomes the one that Unicode has for it. None becomes several, so ß stays, and what is next to it does not matter.
-- expect:
--   STRAßE ÆVINTÝRI ŉ 𐐀 ΣΊΣΥΦΟΣ ᾼ ᾈ ᾘ Ǆ
--   straße ævintýri i 𐐨 σίσυφοσ ᾳ ᾀ ss ǆ
--   ABC-1 abc-1

import Std:IO (println)
import Std:String (toUpper, toLower)

export
main _ =
    let
        _ = println (toUpper "straße ævintýri ŉ 𐐨 σίσυφος ᾳ ᾀ ᾐ ǆ")
        _ = println (toLower "STRAßE ÆVINTÝRI İ 𐐀 ΣΊΣΥΦΟΣ ᾼ ᾈ SS Ǆ")
        _ = println "${toUpper "abc-1"} ${toLower "ABC-1"}"
    in 0
