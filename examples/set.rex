-- Sets: values without duplicates

import Std:Set as Set
import Std:Set (Set)
import Std:String (split)

type Tag = Draft | Public | Pinned

-- | The words of a text, each of them once.
wordsOf : String -> Set String
wordsOf text =
    split " " text |> Set.fromList

test "words that two texts share" =
    let shared = Set.intersect (wordsOf "to be or not to be") (wordsOf "not to worry")
    assert (Set.toList shared == ["not", "to"])

test "a set of any type that has an order" =
    let tags = Set.empty |> Set.insert Pinned |> Set.insert Draft |> Set.insert Pinned
    assert (Set.size tags == 2)
    assert (Set.member Draft tags)
    assert ("${Set.remove Draft tags}" == "Set [Pinned]")

test "going through a set" =
    assert (Set.fromList [3, 1, 3] |> Set.map (\n -> n * 10) |> Set.foldl (\sum n -> sum + n) 0 == 40)
