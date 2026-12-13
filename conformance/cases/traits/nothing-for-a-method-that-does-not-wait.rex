-- Mentioning a method for a type without values is fine, also if an impl does something before
-- it has any arguments: no impl runs.
-- expect:
--   [] [1/1, 2/1]
--   ready
--   [card 1]
--   0

import Std:IO (println)
import Std:List (map, length)

trait Label a where
    label : a -> Int -> String

type Card = Card

-- label takes no argument at once, because this impl does something before it has any
impl Label Card where
    label =
        let _ = println "ready"
        in \_ n -> "card ${n}"

impl Label Int where
    label a n = "${a}/${n}"

labels : Label a => [a] -> [String]
labels xs =
    let f = label
    in map (\x -> f x 1) xs

-- nobody calls f either
both : Label a => [a] -> (a -> Int -> String, Int)
both xs = (label, length xs)

export
main _ =
    let
        _ = println "${labels []} ${labels [1, 2]}"
        _ = println "${labels [Card]}"
        (_, n) = both []
        _ = println "${n}"
    in 0
